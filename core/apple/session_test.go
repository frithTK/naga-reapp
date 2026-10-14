package apple

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"restore/core/downloads"
	"restore/core/env"
	rerr "restore/core/errors"
	ipa "restore/core/package"
	"restore/core/rpc"
)

func TestSessionLeasesBlockMutationUntilAllDevicesFinish(t *testing.T) {
	ledger := filepath.Join(t.TempDir(), "mutations")
	bin := downloadTool(t, "#!/bin/sh\necho mutation >> '"+ledger+"'\nexit 0\n")
	c := New(bin, "", nil, rpc.NewSerial(0), nil, env.Paths{})
	first, err := c.HoldSession(context.Background(), "SYNTHETIC@example.invalid")
	if err != nil {
		t.Fatal(err)
	}
	defer first.Release()
	second, err := c.HoldSession(context.Background(), "synthetic@example.invalid")
	if err != nil {
		t.Fatal(err)
	}
	defer second.Release()
	if err := first.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Login(context.Background(), "another@example.invalid", "synthetic"); err != ErrAccountBusy {
		t.Fatal("login allowed with live leases")
	}
	if err := c.Logout(context.Background()); err != ErrAccountBusy {
		t.Fatal("logout allowed with live leases")
	}
	first.Release()
	first.Release()
	if err := c.Logout(context.Background()); err != ErrAccountBusy {
		t.Fatal("second device lost its account lease")
	}
	if _, err := os.Stat(ledger); !os.IsNotExist(err) {
		t.Fatal("busy auth command reached the tool")
	}
	second.Release()
	if err := c.Logout(context.Background()); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(ledger)
	if err != nil || strings.Count(string(data), "mutation") != 1 {
		t.Fatal("mutation did not resume after release")
	}
}

func TestSessionMismatchAndCancelledStatusReleaseLease(t *testing.T) {
	c := New(downloadTool(t, "#!/bin/sh\nexit 0\n"), "", nil, rpc.NewSerial(0), nil, env.Paths{})
	if _, err := c.HoldSession(context.Background(), "other@example.invalid"); err == nil {
		t.Fatal("wrong owner accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.HoldSession(ctx, ""); err == nil {
		t.Fatal("cancelled capture accepted")
	}
	if err := c.Logout(context.Background()); err != nil {
		t.Fatal("failed capture leaked account lease")
	}
}

func TestPendingTwoFactorBlocksInstallButCodeAndCancelRemainAvailable(t *testing.T) {
	bin := downloadTool(t, "#!/bin/sh\ncase \" $* \" in *\" --auth-code \"*) echo '{\"email\":\"synthetic@example.invalid\"}'; exit 0 ;; *\" auth login \"*) echo 'os error 6' >&2; exit 1 ;; esac\nexit 0\n")
	c := New(bin, "", nil, rpc.NewSerial(0), nil, env.Paths{})
	start, err := c.Login(context.Background(), "synthetic@example.invalid", "synthetic")
	if err != nil || start.State != "needs_2fa" {
		t.Fatal("2FA fixture failed")
	}
	if _, err := c.HoldSession(context.Background(), ""); err != ErrAccountBusy {
		t.Fatal("lease captured half-finished login")
	}
	if account, err := c.SubmitCode(context.Background(), "000000"); err != nil || account.Email == "" {
		t.Fatal("code blocked by pending login")
	}
	lease, err := c.HoldSession(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	lease.Release()
	if _, err := c.Login(context.Background(), "synthetic@example.invalid", "synthetic"); err != nil {
		t.Fatal(err)
	}
	c.CancelLogin()
	lease, err = c.HoldSession(context.Background(), "")
	if err != nil {
		t.Fatal("cancel left pending account lock")
	}
	lease.Release()
}

func TestQueuedLoginCancellationReleasesMutationGuard(t *testing.T) {
	c := New(downloadTool(t, "#!/bin/sh\nexit 0\n"), "", nil, rpc.NewSerial(0), nil, env.Paths{})
	held, release := make(chan struct{}), make(chan struct{})
	go c.StoreQ.Do(context.Background(), func() error { close(held); <-release; return nil })
	<-held
	done := make(chan error, 1)
	go func() { _, err := c.Login(context.Background(), "synthetic@example.invalid", "synthetic"); done <- err }()
	deadline := time.Now().Add(time.Second)
	for {
		c.mu.Lock()
		pending := c.login != nil
		c.mu.Unlock()
		if pending {
			break
		}
		if time.Now().After(deadline) {
			close(release)
			t.Fatal("login not queued")
		}
		time.Sleep(time.Millisecond)
	}
	c.CancelLogin()
	select {
	case err := <-done:
		if e, ok := err.(*rerr.E); !ok || e.Code != rerr.Cancelled {
			t.Fatal("cancelled login succeeded")
		}
	case <-time.After(time.Second):
		close(release)
		t.Fatal("queued cancel hung")
	}
	close(release)
	lease, err := c.HoldSession(context.Background(), "")
	if err != nil {
		t.Fatal("reaped login retained mutation lock")
	}
	lease.Release()
}

func TestCancelKeepsMutationGuardUntilLoginCallReturns(t *testing.T) {
	entered, resume := make(chan struct{}), make(chan struct{})
	c := New(downloadTool(t, "#!/bin/sh\nexit 0\n"), "", nil, rpc.NewSerial(0), func(event string, _ any) {
		if event == "auth.stage" {
			close(entered)
			<-resume
		}
	}, env.Paths{})
	done := make(chan error, 1)
	go func() { _, err := c.Login(context.Background(), "synthetic@example.invalid", "synthetic"); done <- err }()
	select {
	case <-entered:
	case <-time.After(time.Second):
		close(resume)
		t.Fatal("login not active")
	}
	c.CancelLogin()
	if _, err := c.HoldSession(context.Background(), ""); err != ErrAccountBusy {
		close(resume)
		t.Fatal("cancel unlocked an active call")
	}
	if err := c.Logout(context.Background()); err != ErrAccountBusy {
		close(resume)
		t.Fatal("logout overlapped cancelled call")
	}
	close(resume)
	select {
	case err := <-done:
		if e, ok := err.(*rerr.E); !ok || e.Code != rerr.Cancelled {
			t.Fatal("cancelled call reported success")
		}
	case <-time.After(time.Second):
		t.Fatal("cancelled call did not return")
	}
	lease, err := c.HoldSession(context.Background(), "")
	if err != nil {
		t.Fatal("finished call leaked guard")
	}
	lease.Release()
}

func TestDownloadCannotRelabelAnotherAccountsCacheOrPartial(t *testing.T) {
	for _, kind := range []string{"complete", "partial", "unknown-owner", "metadata-write-failure"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			path := destIPAPath(dir, 9, "8")
			if kind == "metadata-write-failure" {
				if err := os.Mkdir(path+".json", 0o700); err != nil {
					t.Fatal(err)
				}
			} else {
				file := path
				if kind == "partial" {
					file = tmpIPAPath(path)
				}
				if err := os.WriteFile(file, []byte("synthetic-package"), 0o600); err != nil {
					t.Fatal(err)
				}
				if kind != "unknown-owner" {
					if err := downloads.WriteSidecar(path, downloads.Sidecar{AppID: 9, Email: "other@example.invalid"}); err != nil {
						t.Fatal(err)
					}
				}
			}
			c := New(downloadTool(t, "#!/bin/sh\nexit 0\n"), "", nil, rpc.NewSerial(0), nil, env.Paths{IPADir: dir})
			if _, err := c.DownloadStart(context.Background(), 9, "8", dir, ""); err == nil {
				t.Fatal("unsafe cache/download accepted")
			}
			if kind == "complete" || kind == "partial" {
				sc, err := downloads.ReadInstallSidecar(path)
				if err != nil || sc.Email != "other@example.invalid" {
					t.Fatal("cached owner changed")
				}
			}
			if err := c.Logout(context.Background()); err != nil {
				t.Fatal("failed download retained account lock")
			}
		})
	}
}

func TestSameOwnerCacheRetainsTheActualPackageIdentity(t *testing.T) {
	dir := t.TempDir()
	path := destIPAPath(dir, 9, "8")
	data, err := os.ReadFile(filepath.Join("..", "package", "testdata", "tiny.ipa"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := downloads.WriteSidecar(path, downloads.Sidecar{AppID: 9, Email: "SYNTHETIC@example.invalid"}); err != nil {
		t.Fatal(err)
	}
	expected, err := ipa.Inspect(path)
	if err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(dir, "download-called")
	done := make(chan map[string]any, 1)
	bin := downloadTool(t, "#!/bin/sh\ncase \" $* \" in *\" download \"*) echo called > '"+marker+"'; exit 1 ;; esac\nexit 0\n")
	c := New(bin, "", nil, rpc.NewSerial(0), func(event string, value any) {
		if event == "download.done" {
			done <- value.(map[string]any)
		}
	}, env.Paths{IPADir: dir})
	start, err := c.DownloadStart(context.Background(), 9, "8", dir, expected.ShortVersion)
	if err != nil {
		t.Fatal(err)
	}
	c.mu.Lock()
	job := c.downloads[start.JobID]
	c.mu.Unlock()
	select {
	case result := <-done:
		if result["bundle_id"] != expected.BundleID || result["version"] != expected.ShortVersion {
			t.Fatal("numeric filename replaced actual package identity")
		}
	case <-time.After(time.Second):
		t.Fatal("same-owner cache was not reused")
	}
	if job != nil {
		select {
		case <-job.done:
		case <-time.After(time.Second):
			t.Fatal("download completion retained worker")
		}
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("cached IPA downloaded again")
	}
	sc, err := downloads.ReadInstallSidecar(path)
	if err != nil || sc.BundleID != expected.BundleID || sc.Version != expected.ShortVersion || !downloads.AllowInstall(sc.Email, "synthetic@example.invalid") {
		t.Fatal("same-owner metadata not preserved")
	}
	if err := c.Logout(context.Background()); err != nil {
		t.Fatal("completed cache reuse retained account lock")
	}
}
