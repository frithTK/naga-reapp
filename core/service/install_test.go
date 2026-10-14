package service

import (
	"archive/zip"
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"restore/core/devices"
	"restore/core/jobs"
	"restore/core/rpc"
)

func serviceIPA(t *testing.T, root string) string {
	t.Helper()
	path := filepath.Join(root, "test.ipa")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(file)
	p, err := z.Create("Payload/Test.app/Info.plist")
	if err != nil {
		t.Fatal(err)
	}
	_, err = io.WriteString(p, `<plist version="1.0"><dict><key>CFBundleIdentifier</key><string>com.naga.test</string><key>CFBundleShortVersionString</key><string>1.0</string></dict></plist>`)
	if err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}
func installService(t *testing.T, run jobs.Runner, reconcilers ...jobs.Reconciler) (*Service, jobs.Request) {
	t.Helper()
	root := t.TempDir()
	lib := filepath.Join(root, "ipa")
	if err := os.Mkdir(lib, 0o700); err != nil {
		t.Fatal(err)
	}
	request := jobs.Request{JobID: "client-known-id", UDID: "synthetic-device", IPA: serviceIPA(t, lib), Bundle: "com.naga.test"}
	srv := rpc.NewServer(nil)
	var reconcile jobs.Reconciler
	if len(reconcilers) > 0 {
		reconcile = reconcilers[0]
	}
	m, err := jobs.New(srv.Context(), filepath.Join(root, "jobs"), jobs.Options{Library: lib, Run: run, Reconcile: reconcile})
	if err != nil {
		t.Fatal(err)
	}
	s := &Service{RPC: srv, InstallJobs: m}
	s.register()
	t.Cleanup(func() { srv.Stop(); s.Close() })
	return s, request
}
func params(t *testing.T, value any) json.RawMessage {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestBeginLostAckAndLegacyStartUseSameJob(t *testing.T) {
	ready, release := make(chan struct{}), make(chan struct{})
	var mu sync.Mutex
	calls := 0
	s, req := installService(t, func(ctx context.Context, _ jobs.RunRequest, h jobs.Hooks) (*devices.InstallResult, error) {
		mu.Lock()
		calls++
		mu.Unlock()
		close(ready)
		select {
		case <-release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		if err := h.BeforeEffect(); err != nil {
			return nil, err
		}
		if err := h.Confirmed(); err != nil {
			return nil, err
		}
		return &devices.InstallResult{OK: true, Bundle: "com.naga.test", Version: "1.0"}, nil
	})
	if _, err := s.installBegin(context.Background(), params(t, req)); err != nil {
		t.Fatal(err)
	} // Discard ack.
	select {
	case <-ready:
	case <-time.After(time.Second):
		t.Fatal("worker not ready")
	}
	if result, err := s.installStatus(context.Background(), params(t, map[string]string{"job_id": req.JobID})); err != nil || result.(jobs.Status).Stage.Terminal() {
		t.Fatalf("lost ack status: %v", err)
	}
	if _, err := s.installBegin(context.Background(), params(t, req)); err != nil {
		t.Fatal(err)
	}
	done := make(chan any, 1)
	fail := make(chan error, 1)
	go func() {
		result, err := s.installStart(context.Background(), params(t, req))
		if err != nil {
			fail <- err
		} else {
			done <- result
		}
	}()
	select {
	case <-done:
		t.Fatal("legacy start returned before terminal state")
	case err := <-fail:
		t.Fatal(err)
	case <-time.After(30 * time.Millisecond):
	}
	close(release)
	select {
	case result := <-done:
		if !result.(*devices.InstallResult).OK {
			t.Fatal("legacy result changed")
		}
	case err := <-fail:
		t.Fatal(err)
	case <-time.After(time.Second):
		t.Fatal("legacy start did not complete")
	}
	mu.Lock()
	defer mu.Unlock()
	if calls != 1 {
		t.Fatalf("duplicate install: %d", calls)
	}
}

func TestStatusAndCancelRPCRemainResponsiveDuringWorker(t *testing.T) {
	ready := make(chan struct{})
	s, req := installService(t, func(ctx context.Context, _ jobs.RunRequest, _ jobs.Hooks) (*devices.InstallResult, error) {
		close(ready)
		<-ctx.Done()
		return nil, ctx.Err()
	})
	in, writer := io.Pipe()
	output, outWriter := io.Pipe()
	defer in.Close()
	defer output.Close()
	serveDone := make(chan error, 1)
	go func() { serveDone <- s.RPC.Serve(in, outWriter); outWriter.Close() }()
	responses := make(chan rpc.Response, 8)
	go func() {
		scanner := bufio.NewScanner(output)
		for scanner.Scan() {
			var response rpc.Response
			if json.Unmarshal(scanner.Bytes(), &response) == nil {
				responses <- response
			}
		}
	}()
	send := func(id int, method string, value any) {
		t.Helper()
		data := params(t, map[string]any{"id": id, "method": method, "params": value})
		if _, err := writer.Write(append(data, '\n')); err != nil {
			t.Fatal(err)
		}
	}
	read := func(id string) rpc.Response {
		t.Helper()
		select {
		case response := <-responses:
			if string(response.ID) != id {
				t.Fatal("wrong response ID")
			}
			return response
		case <-time.After(time.Second):
			t.Fatal("RPC blocked by worker")
			return rpc.Response{}
		}
	}
	send(1, "install.begin", req)
	if !read("1").OK {
		t.Fatal("begin failed")
	}
	select {
	case <-ready:
	case <-time.After(time.Second):
		t.Fatal("worker not ready")
	}
	send(2, "install.status", map[string]string{"job_id": req.JobID})
	if !read("2").OK {
		t.Fatal("status failed")
	}
	send(3, "install.cancel", map[string]string{"job_id": req.JobID})
	if !read("3").OK {
		t.Fatal("cancel failed")
	}
	ctx, stop := context.WithTimeout(context.Background(), time.Second)
	defer stop()
	status, err := s.InstallJobs.Wait(ctx, req.JobID)
	if err != nil || status.Stage != jobs.Cancelled {
		t.Fatalf("cancelled state: %v", err)
	}
	writer.Close()
	select {
	case err := <-serveDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("EOF stuck")
	}
}

func TestExplicitLegacyRetryReconcilesBeforeNewInstall(t *testing.T) {
	ready := make(chan struct{})
	var calls, queries atomic.Int32
	s, req := installService(t, func(ctx context.Context, _ jobs.RunRequest, h jobs.Hooks) (*devices.InstallResult, error) {
		if err := h.BeforeEffect(); err != nil {
			return nil, err
		}
		if calls.Add(1) == 1 {
			close(ready)
			<-ctx.Done()
			return nil, ctx.Err()
		}
		if queries.Load() != 1 {
			return nil, jobs.ErrDeviceBusy
		}
		if err := h.Confirmed(); err != nil {
			return nil, err
		}
		return &devices.InstallResult{OK: true}, nil
	}, func(context.Context, devices.Target, string) (jobs.Observation, error) {
		queries.Add(1)
		return jobs.Observation{Present: true, Version: "1.0"}, nil
	})
	if _, err := s.installBegin(context.Background(), params(t, req)); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ready:
	case <-time.After(time.Second):
		t.Fatal("first worker not ready")
	}
	if _, err := s.InstallJobs.Cancel(req.JobID); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithTimeout(context.Background(), time.Second)
	defer stop()
	if status, err := s.InstallJobs.Wait(ctx, req.JobID); err != nil || status.Stage != jobs.Interrupted {
		t.Fatal("first operation not interrupted")
	}
	req.JobID = ""
	result, err := s.installStart(ctx, params(t, req))
	if err != nil || !result.(*devices.InstallResult).OK || calls.Load() != 2 || queries.Load() != 1 {
		t.Fatalf("explicit legacy retry: %v", err)
	}
}
