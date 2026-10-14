//go:build linux

package service

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"restore/core/apple"
	"restore/core/devices"
	"restore/core/downloads"
	"restore/core/env"
	"restore/core/jobs"
	"restore/core/rpc"
)

type ownershipBackend struct {
	fakeDeviceBackend
	install func(context.Context, devices.InstallRequest, *devices.InstallHooks) (*devices.InstallResult, error)
}

func (b *ownershipBackend) Install(ctx context.Context, req devices.InstallRequest, hooks *devices.InstallHooks) (*devices.InstallResult, error) {
	return b.install(ctx, req, hooks)
}

func ownedInstallService(t *testing.T, owner string, run func(context.Context, devices.InstallRequest, *devices.InstallHooks) (*devices.InstallResult, error)) (*Service, jobs.Request, string) {
	t.Helper()
	root := t.TempDir()
	lib := filepath.Join(root, "ipa")
	if err := os.Mkdir(lib, 0o700); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(root, "account.json")
	if err := os.WriteFile(state, []byte(`{"email":"synthetic@example.invalid"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "store")
	quote := func(value string) string { return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'" }
	body := "#!/bin/sh\ncase \" $* \" in *\" auth info \"*) cat " + quote(state) + " ;; *\" auth revoke \"*) printf '%s' '{}' > " + quote(state) + " ;; *\" auth login \"*) printf '%s' '{\"email\":\"switched@example.invalid\"}' > " + quote(state) + "; cat " + quote(state) + " ;; esac\n"
	if err := os.WriteFile(bin, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	srv := rpc.NewServer(nil)
	paths := env.Paths{StateDir: root, IPADir: lib}
	s := New(paths, nil, srv, apple.New(bin, "", nil, rpc.NewSerial(0), nil, paths), &ownershipBackend{install: run})
	t.Cleanup(func() { srv.Stop(); s.Close() })
	path := serviceIPA(t, lib)
	if owner != "" {
		if err := downloads.WriteSidecar(path, downloads.Sidecar{AppID: 9, Email: owner}); err != nil {
			t.Fatal(err)
		}
	}
	return s, jobs.Request{JobID: "owned-job", UDID: "synthetic-device", IPA: path, Bundle: "com.naga.test"}, state
}

func ownershipWait(t *testing.T, s *Service, id string) jobs.Status {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	status, err := s.InstallJobs.Wait(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return status
}

func TestStoreInstallPinsAccountUntilCancellationAndAllowsLocalImport(t *testing.T) {
	for _, imported := range []bool{false, true} {
		t.Run(map[bool]string{false: "store", true: "import"}[imported], func(t *testing.T) {
			ready := make(chan struct{})
			owner := "synthetic@example.invalid"
			if imported {
				owner = ""
			}
			s, req, state := ownedInstallService(t, owner, func(ctx context.Context, req devices.InstallRequest, _ *devices.InstallHooks) (*devices.InstallResult, error) {
				if req.File == nil {
					t.Error("opened snapshot missing")
				}
				close(ready)
				<-ctx.Done()
				return nil, ctx.Err()
			})
			if _, err := s.installBegin(context.Background(), params(t, req)); err != nil {
				t.Fatal(err)
			}
			select {
			case <-ready:
			case <-time.After(time.Second):
				t.Fatal("backend not ready")
			}
			_, loginErr := s.authLogin(context.Background(), params(t, loginParams{Email: "switched@example.invalid", Password: "synthetic"}))
			_, logoutErr := s.authLogout(context.Background(), nil)
			if imported {
				if loginErr != nil || logoutErr != nil {
					t.Fatal("import incorrectly blocked account changes")
				}
			} else {
				if loginErr != apple.ErrAccountBusy || logoutErr != apple.ErrAccountBusy {
					t.Fatal("account changed while store install was active")
				}
				data, _ := os.ReadFile(state)
				if !strings.Contains(string(data), "synthetic@example.invalid") {
					t.Fatal("busy command changed session")
				}
			}
			if _, err := s.installCancel(context.Background(), params(t, installJobParams{JobID: req.JobID})); err != nil {
				t.Fatal(err)
			}
			if status := ownershipWait(t, s, req.JobID); status.Stage != jobs.Cancelled {
				t.Fatal("pre-effect cancellation became uncertain")
			}
			if _, err := s.authLogout(context.Background(), nil); err != nil {
				t.Fatal("finished install leaked account lock")
			}
		})
	}
}

func TestWrongOrLostSessionCannotStartStoreBackend(t *testing.T) {
	for _, scenario := range []string{"wrong-owner", "logged-out", "unknown-info"} {
		t.Run(scenario, func(t *testing.T) {
			var calls atomic.Int32
			owner := "synthetic@example.invalid"
			if scenario == "wrong-owner" {
				owner = "another@example.invalid"
			}
			s, req, state := ownedInstallService(t, owner, func(context.Context, devices.InstallRequest, *devices.InstallHooks) (*devices.InstallResult, error) {
				calls.Add(1)
				return nil, nil
			})
			if scenario == "logged-out" {
				if err := os.WriteFile(state, []byte(`{}`), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if scenario == "unknown-info" {
				if err := os.WriteFile(state, []byte(`invalid`), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := s.installBegin(context.Background(), params(t, req)); err != nil {
				t.Fatal(err)
			}
			status := ownershipWait(t, s, req.JobID)
			if status.Stage != jobs.Failed || status.Effect != "none" || calls.Load() != 0 {
				t.Fatal("unverified owner reached backend")
			}
			public, _ := json.Marshal(status)
			if strings.Contains(string(public), "@") || strings.Contains(string(public), state) {
				t.Fatal("account identity leaked into status")
			}
			if _, err := s.authLogout(context.Background(), nil); err != nil {
				t.Fatal("authorization failure retained account lock")
			}
		})
	}
}

func TestExternalSessionChangeIsRejectedBeforeEffect(t *testing.T) {
	ready, resume := make(chan struct{}), make(chan struct{})
	var effects atomic.Int32
	s, req, state := ownedInstallService(t, "synthetic@example.invalid", func(ctx context.Context, _ devices.InstallRequest, hooks *devices.InstallHooks) (*devices.InstallResult, error) {
		close(ready)
		select {
		case <-resume:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		if err := hooks.BeforeCommand(); err != nil {
			return nil, err
		}
		effects.Add(1)
		return &devices.InstallResult{OK: true}, nil
	})
	if _, err := s.installBegin(context.Background(), params(t, req)); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ready:
	case <-time.After(time.Second):
		t.Fatal("backend not ready")
	}
	if err := os.WriteFile(state, []byte(`{"email":"external@example.invalid"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	close(resume)
	status := ownershipWait(t, s, req.JobID)
	if status.Stage != jobs.Failed || status.Effect != "none" || status.Error.Code != "ACCOUNT_MISMATCH_LIBRARY" || effects.Load() != 0 {
		t.Fatal("external session change reached command")
	}
}
