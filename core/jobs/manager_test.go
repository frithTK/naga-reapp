package jobs

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"restore/core/devices"
	rerr "restore/core/errors"
)

func tinyIPA(t *testing.T, path string) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(file)
	plist, err := z.Create("Payload/Test.app/Info.plist")
	if err != nil {
		t.Fatal(err)
	}
	_, err = plist.Write([]byte(`<?xml version="1.0"?><plist version="1.0"><dict><key>CFBundleIdentifier</key><string>com.naga.test</string><key>CFBundleShortVersionString</key><string>1.0</string><key>MinimumOSVersion</key><string>12.0</string></dict></plist>`))
	if err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	if err = file.Close(); err != nil {
		t.Fatal(err)
	}
}
func setup(t *testing.T, run Runner) (*Manager, Request, string) {
	t.Helper()
	root := t.TempDir()
	lib := filepath.Join(root, "ipa")
	if err := os.Mkdir(lib, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(lib, "test.ipa")
	tinyIPA(t, path)
	m, err := New(context.Background(), filepath.Join(root, "jobs"), Options{Library: lib, Run: run, MaxJobs: 32})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Close)
	return m, Request{JobID: "test-job", UDID: "synthetic-private-device", IPA: path, Bundle: "com.naga.test"}, root
}
func waitTerminal(t *testing.T, m *Manager, id string) Status {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	status, err := m.Wait(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return status
}
func await(t *testing.T, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(3 * time.Second):
		t.Fatal("worker did not reach checkpoint")
	}
}

func TestReplayCancelAndDeviceClaims(t *testing.T) {
	entered := make(chan struct{}, 3)
	var calls atomic.Int32
	m, req, _ := setup(t, func(ctx context.Context, _ RunRequest, h Hooks) (*devices.InstallResult, error) {
		calls.Add(1)
		if err := h.Stage(Checking); err != nil {
			return nil, err
		}
		entered <- struct{}{}
		<-ctx.Done()
		return nil, ctx.Err()
	})
	start := time.Now()
	ack, err := m.Begin(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > time.Second || ack.JobID != req.JobID {
		t.Fatal("begin waited for worker")
	}
	await(t, entered)
	if _, err := m.Begin(context.Background(), req); err != nil || calls.Load() != 1 {
		t.Fatal("replay started another worker")
	}
	changed := req
	changed.Bundle = "com.naga.other"
	if _, err := m.Begin(context.Background(), changed); err != ErrConflict {
		t.Fatalf("conflict: %v", err)
	}
	changed = req
	changed.JobID = "second-job"
	if _, err := m.Begin(context.Background(), changed); err != ErrDeviceBusy {
		t.Fatalf("claim: %v", err)
	}
	if _, err := m.Cancel(req.JobID); err != nil {
		t.Fatal(err)
	}
	status := waitTerminal(t, m, req.JobID)
	if status.Stage != Cancelled || status.Effect != "none" || !status.Durable {
		t.Fatalf("cancel: %+v", status)
	}
	if _, err := m.Begin(context.Background(), changed); err != nil {
		t.Fatal("device not released before effect")
	}
	await(t, entered)
	if calls.Load() != 2 {
		t.Fatal("unexpected worker count")
	}
}

func TestCancelAfterEffectRequiresReconciliation(t *testing.T) {
	entered := make(chan struct{}, 2)
	m, req, _ := setup(t, func(ctx context.Context, _ RunRequest, h Hooks) (*devices.InstallResult, error) {
		if err := h.BeforeEffect(); err != nil {
			return nil, err
		}
		entered <- struct{}{}
		<-ctx.Done()
		return nil, ctx.Err()
	})
	m.opts.Reconcile = func(context.Context, devices.Target, string) (Observation, error) {
		return Observation{Present: true, Version: "1.0"}, nil
	}
	if _, err := m.Begin(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	await(t, entered)
	if _, err := m.Cancel(req.JobID); err != nil {
		t.Fatal(err)
	}
	status := waitTerminal(t, m, req.JobID)
	if status.Stage != Interrupted || status.Effect != "intent" || status.Error.Code != "INSTALL_INTERRUPTED" {
		t.Fatalf("unsafe cancellation: %+v", status)
	}
	other := req
	other.JobID = "explicit-next-job"
	if _, err := m.Begin(context.Background(), other); err != ErrDeviceBusy {
		t.Fatal("uncertain device was released")
	}
	status, err := m.Reconcile(context.Background(), req.JobID)
	if err != nil || status.Stage != Interrupted || status.Observation == nil || !status.Observation.MatchesExpected {
		t.Fatalf("reconcile: %v %+v", err, status)
	}
	if _, err := m.Begin(context.Background(), other); err != nil {
		t.Fatal("reconciled device still locked")
	}
	await(t, entered)
}

func TestImmutableSnapshotAndDurableEffect(t *testing.T) {
	ready, release := make(chan struct{}), make(chan struct{})
	var journalPath string
	m, req, root := setup(t, func(ctx context.Context, input RunRequest, h Hooks) (*devices.InstallResult, error) {
		close(ready)
		select {
		case <-release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		if err := verifyDigest(ctx, input.IPA, input.SHA256); err != nil {
			return nil, err
		}
		if err := h.BeforeEffect(); err != nil {
			return nil, err
		}
		data, err := os.ReadFile(journalPath)
		if err != nil {
			return nil, err
		}
		var persisted record
		if json.Unmarshal(data, &persisted) != nil || persisted.Status.Effect != "intent" {
			return nil, errors.New("intent not durable")
		}
		if err := h.Confirmed(); err != nil {
			return nil, err
		}
		return &devices.InstallResult{OK: true, Bundle: "com.naga.test", Version: "1.0"}, nil
	})
	journalPath = filepath.Join(root, "jobs", req.JobID+".json")
	if _, err := m.Begin(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	await(t, ready)
	// After the snapshot is checked, replacement of the library path cannot
	// change the exact file handed to the backend.
	if err := os.WriteFile(req.IPA, []byte("replacement"), 0o600); err != nil {
		t.Fatal(err)
	}
	close(release)
	status := waitTerminal(t, m, req.JobID)
	if status.Stage != Done || status.Effect != "confirmed" || status.Result == nil || !status.Result.OK {
		t.Fatalf("snapshot install: %+v", status)
	}
	if _, err := os.Stat(m.snapshotPath(req.JobID)); !os.IsNotExist(err) {
		t.Fatal("successful snapshot not cleaned")
	}
	m.Close()
	m2, err := New(context.Background(), filepath.Join(root, "jobs"), Options{Library: m.opts.Library, Run: m.opts.Run})
	if err != nil {
		t.Fatal(err)
	}
	defer m2.Close()
	if replay, err := m2.Begin(context.Background(), req); err != nil || replay.Stage != Done || replay.Generation == status.Generation {
		t.Fatalf("terminal replay: %v", err)
	}
}

func TestLibraryBoundaryAndSnapshotTampering(t *testing.T) {
	var calls atomic.Int32
	m, req, root := setup(t, func(ctx context.Context, input RunRequest, h Hooks) (*devices.InstallResult, error) {
		calls.Add(1)
		if err := os.WriteFile(input.IPA, []byte("tampered"), 0o600); err != nil {
			return nil, err
		}
		if err := h.BeforeEffect(); err != nil {
			return nil, err
		}
		return &devices.InstallResult{OK: true}, nil
	})
	out := filepath.Join(root, "outside.ipa")
	tinyIPA(t, out)
	outside := req
	outside.IPA = out
	if _, err := m.Begin(context.Background(), outside); err == nil {
		t.Fatal("outside library accepted")
	}
	if runtime.GOOS != "windows" {
		link := filepath.Join(m.opts.Library, "escape.ipa")
		if err := os.Symlink(out, link); err != nil {
			t.Fatal(err)
		}
		outside.IPA = link
		if _, err := m.Begin(context.Background(), outside); err == nil {
			t.Fatal("symlink escape accepted")
		}
	}
	if calls.Load() != 0 {
		t.Fatal("invalid path reached backend")
	}
	if _, err := m.Begin(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	status := waitTerminal(t, m, req.JobID)
	if status.Stage != Failed || status.Effect != "none" || status.Error.Code != "IPA_CHANGED" {
		t.Fatalf("tampering: %+v", status)
	}
}

func TestStorageFailureCannotLaunchOrReportSuccess(t *testing.T) {
	for _, when := range []string{"intent", "terminal"} {
		t.Run(when, func(t *testing.T) {
			var root string
			var launched atomic.Int32
			m, req, dir := setup(t, func(ctx context.Context, _ RunRequest, h Hooks) (*devices.InstallResult, error) {
				breakStore := func() error {
					if err := os.Rename(root, root+".offline"); err != nil {
						return err
					}
					return os.WriteFile(root, []byte("unavailable"), 0o600)
				}
				if when == "intent" {
					if err := breakStore(); err != nil {
						return nil, err
					}
				}
				if err := h.BeforeEffect(); err != nil {
					return nil, err
				}
				launched.Add(1)
				if err := h.Confirmed(); err != nil {
					return nil, err
				}
				if when == "terminal" {
					if err := breakStore(); err != nil {
						return nil, err
					}
				}
				return &devices.InstallResult{OK: true}, nil
			})
			root = filepath.Join(dir, "jobs")
			if _, err := m.Begin(context.Background(), req); err != nil {
				t.Fatal(err)
			}
			status := waitTerminal(t, m, req.JobID)
			if status.Stage != Interrupted || status.Durable || status.Result != nil || status.Error.Code != "INSTALL_JOURNAL_UNAVAILABLE" {
				t.Fatalf("uncommitted result: %+v", status)
			}
			if when == "intent" && launched.Load() != 0 {
				t.Fatal("launched without durable intent")
			}
		})
	}
}

func TestStatusAndJournalNeverIncludeNativeErrors(t *testing.T) {
	m, req, root := setup(t, func(context.Context, RunRequest, Hooks) (*devices.InstallResult, error) {
		return nil, rerr.New(rerr.InstallFailed, "synthetic-private-message").WithRaw("synthetic-private-token")
	})
	if _, err := m.Begin(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	status := waitTerminal(t, m, req.JobID)
	public, _ := json.Marshal(status)
	if strings.Contains(string(public), "synthetic-private") || strings.Contains(string(public), req.IPA) {
		t.Fatal("private data in public status")
	}
	data, err := os.ReadFile(filepath.Join(root, "jobs", req.JobID+".json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "synthetic-private-token") || strings.Contains(string(data), "synthetic-private-message") {
		t.Fatal("native errors persisted")
	}
	if runtime.GOOS != "windows" {
		info, _ := os.Stat(filepath.Join(root, "jobs"))
		if info.Mode().Perm() != 0o700 {
			t.Fatal("journal directory not private")
		}
		info, _ = os.Stat(filepath.Join(root, "jobs", req.JobID+".json"))
		if info.Mode().Perm() != 0o600 {
			t.Fatal("journal not private")
		}
	}
}

func TestJournalLockAndCorruptionFailClosed(t *testing.T) {
	m, _, root := setup(t, func(context.Context, RunRequest, Hooks) (*devices.InstallResult, error) { return nil, nil })
	if second, err := New(context.Background(), filepath.Join(root, "jobs"), m.opts); err == nil {
		second.Close()
		t.Fatal("two owners of journal")
	}
	m.Close()
	if err := os.WriteFile(filepath.Join(root, "jobs", "broken.json"), []byte("invalid journal"), 0o600); err != nil {
		t.Fatal(err)
	}
	if second, err := New(context.Background(), filepath.Join(root, "jobs"), m.opts); err == nil {
		second.Close()
		t.Fatal("corrupt journal silently ignored")
	}
}

func TestBlockedEventConsumerDoesNotBlockCancelOrLoseTerminal(t *testing.T) {
	root := t.TempDir()
	lib := filepath.Join(root, "ipa")
	if err := os.Mkdir(lib, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(lib, "test.ipa")
	tinyIPA(t, path)
	blocked, release := make(chan struct{}), make(chan struct{})
	received := make(chan Status, 8)
	var once sync.Once
	m, err := New(context.Background(), filepath.Join(root, "jobs"), Options{Library: lib, MaxJobs: 8, Run: func(ctx context.Context, _ RunRequest, _ Hooks) (*devices.InstallResult, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}, Emit: func(status Status) { once.Do(func() { close(blocked); <-release }); received <- status }})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if _, err := m.Begin(context.Background(), Request{JobID: "events-job", UDID: "synthetic-device", IPA: path}); err != nil {
		t.Fatal(err)
	}
	await(t, blocked)
	if _, err := m.Cancel("events-job"); err != nil {
		t.Fatal(err)
	}
	if status := waitTerminal(t, m, "events-job"); status.Stage != Cancelled {
		t.Fatal("event sink blocked cancellation")
	}
	close(release)
	deadline := time.After(time.Second)
	for {
		select {
		case status := <-received:
			if status.Stage.Terminal() {
				if status.JobID != "events-job" || status.Stage != Cancelled {
					t.Fatal("wrong terminal event")
				}
				return
			}
		case <-deadline:
			t.Fatal("terminal event lost")
		}
	}
}

func TestActiveLimitAndWaitDeadlineDoNotDuplicateOrCancelJob(t *testing.T) {
	ready := make(chan struct{})
	m, req, _ := setup(t, func(ctx context.Context, _ RunRequest, _ Hooks) (*devices.InstallResult, error) {
		close(ready)
		<-ctx.Done()
		return nil, ctx.Err()
	})
	m.opts.MaxActive = 1
	if _, err := m.Begin(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	await(t, ready)
	other := req
	other.JobID = "other-job"
	other.UDID = "other-device"
	if _, err := m.Begin(context.Background(), other); err == nil {
		t.Fatal("active worker limit ignored")
	}
	if _, err := m.Begin(context.Background(), req); err != nil {
		t.Fatal("limit blocked idempotent replay")
	}
	ctx, stop := context.WithTimeout(context.Background(), time.Millisecond)
	defer stop()
	if _, err := m.Wait(ctx, req.JobID); err == nil {
		t.Fatal("wait deadline ignored")
	}
	if status, err := m.Status(req.JobID); err != nil || status.Stage.Terminal() || status.CancelRequested {
		t.Fatal("wait timeout cancelled remote job")
	}
}
