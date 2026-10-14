//go:build linux

package jobs

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"restore/core/devices"
)

func TestJobCrashHelper(t *testing.T) {
	mode := os.Getenv("NAGA_JOB_CRASH_HELPER")
	if mode == "" {
		return
	}
	root := os.Getenv("NAGA_JOB_CRASH_ROOT")
	lib := filepath.Join(root, "ipa")
	m, err := New(context.Background(), filepath.Join(root, "jobs"), Options{Library: lib, Run: func(ctx context.Context, _ RunRequest, h Hooks) (*devices.InstallResult, error) {
		if err := h.Stage(Checking); err != nil {
			return nil, err
		}
		if mode == "after" {
			if err := h.BeforeEffect(); err != nil {
				return nil, err
			}
		}
		fmt.Fprintln(os.Stdout, "READY")
		<-ctx.Done()
		return nil, ctx.Err()
	}})
	if err != nil {
		os.Exit(3)
	}
	if _, err := m.Begin(context.Background(), Request{JobID: "crash-job", UDID: "synthetic-device", IPA: filepath.Join(lib, "test.ipa")}); err != nil {
		os.Exit(4)
	}
	for {
		time.Sleep(time.Hour)
	}
}
func TestCrashRecoveryDoesNotReplayEffects(t *testing.T) {
	for _, mode := range []string{"before", "after"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			lib := filepath.Join(root, "ipa")
			if err := os.Mkdir(lib, 0o700); err != nil {
				t.Fatal(err)
			}
			tinyIPA(t, filepath.Join(lib, "test.ipa"))
			bin, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			child := exec.Command(bin, "-test.run=^TestJobCrashHelper$")
			child.Env = append(os.Environ(), "NAGA_JOB_CRASH_HELPER="+mode, "NAGA_JOB_CRASH_ROOT="+root)
			stdout, err := child.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := child.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() { _ = child.Process.Kill(); _ = child.Wait() }()
			ready := make(chan bool, 1)
			go func() {
				line, err := bufio.NewReader(stdout).ReadString('\n')
				ready <- err == nil && line == "READY\n"
			}()
			select {
			case ok := <-ready:
				if !ok {
					t.Fatal("helper not ready")
				}
			case <-time.After(5 * time.Second):
				t.Fatal("helper timeout")
			}
			_ = child.Process.Kill()
			_ = child.Wait()
			var replay atomic.Int32
			m, err := New(context.Background(), filepath.Join(root, "jobs"), Options{Library: lib, Run: func(context.Context, RunRequest, Hooks) (*devices.InstallResult, error) {
				replay.Add(1)
				return &devices.InstallResult{OK: true}, nil
			}})
			if err != nil {
				t.Fatal(err)
			}
			defer m.Close()
			status, err := m.Status("crash-job")
			if err != nil || status.Stage != Interrupted || !status.Durable {
				t.Fatalf("recovery: %v %+v", err, status)
			}
			wantEffect := "none"
			if mode == "after" {
				wantEffect = "intent"
			}
			if status.Effect != wantEffect {
				t.Fatalf("lost intent: %s", status.Effect)
			}
			request := Request{JobID: "crash-job", UDID: "synthetic-device", IPA: filepath.Join(lib, "test.ipa")}
			if _, err := m.Begin(context.Background(), request); err != nil {
				t.Fatal(err)
			}
			if replay.Load() != 0 {
				t.Fatal("crashed operation replayed")
			}
		})
	}
}
