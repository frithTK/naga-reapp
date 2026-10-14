package rpc_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"

	"restore/core/rpc"
)

func TestPingAndEOF(t *testing.T) {
	srv := rpc.NewServer(nil)
	srv.Handle("core.ping", func(ctx context.Context, params json.RawMessage) (any, error) {
		return map[string]any{"version": rpc.Version}, nil
	})
	in := strings.NewReader(`{"id":1,"method":"core.ping"}` + "\n")
	var out bytes.Buffer
	if err := srv.Serve(in, &out); err != nil && err != io.EOF {
		t.Fatal(err)
	}
	line := strings.TrimSpace(out.String())
	if strings.Count(line, "\n") > 0 {
		t.Fatalf("expected one line, got %q", out.String())
	}
	var resp rpc.Response
	if err := json.Unmarshal([]byte(line), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.OK {
		t.Fatalf("not ok: %+v", resp)
	}
}

func TestSerialOrder(t *testing.T) {
	s := rpc.NewSerial(20 * time.Millisecond)
	order := make(chan int, 2)
	go func() {
		_ = s.Do(context.Background(), func() error {
			order <- 1
			time.Sleep(30 * time.Millisecond)
			return nil
		})
	}()
	time.Sleep(5 * time.Millisecond)
	_ = s.Do(context.Background(), func() error {
		order <- 2
		return nil
	})
	if <-order != 1 || <-order != 2 {
		t.Fatal("not serialized")
	}
}

func TestEOFUnblocksRunningHandler(t *testing.T) {
	srv := rpc.NewServer(nil)
	started := make(chan struct{})
	srv.Handle("wait", func(ctx context.Context, _ json.RawMessage) (any, error) {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	})
	in, writer := io.Pipe()
	defer in.Close()
	done := make(chan error, 1)
	go func() { done <- srv.Serve(in, io.Discard) }()
	if _, err := io.WriteString(writer, "{\"id\":1,\"method\":\"wait\"}\n"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("handler did not start")
	}
	_ = writer.Close()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		srv.Stop()
		t.Fatal("EOF waited for handler before cancelling its context")
	}
}

func TestQueuedCancellationDoesNotWaitForOwner(t *testing.T) {
	queue := rpc.NewSerial(0)
	entered, release, ownerDone := make(chan struct{}), make(chan struct{}), make(chan struct{})
	defer func() { close(release); <-ownerDone }()
	go func() {
		defer close(ownerDone)
		_ = queue.Do(context.Background(), func() error { close(entered); <-release; return nil })
	}()
	<-entered
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	called := make(chan struct{}, 1)
	go func() { done <- queue.Do(ctx, func() error { called <- struct{}{}; return nil }) }()
	cancel()
	select {
	case err := <-done:
		if err != context.Canceled {
			t.Fatalf("got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("cancelled request still waits for queue owner")
	}
	select {
	case <-called:
		t.Fatal("cancelled callback ran")
	default:
	}
	select {
	case <-ownerDone:
		t.Fatal("owner was released early")
	default:
	}
}
