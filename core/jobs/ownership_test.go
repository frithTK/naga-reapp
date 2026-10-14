package jobs

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"

	"restore/core/devices"
	"restore/core/downloads"
)

func TestAcceptedOwnerIsCapturedBeforeWorkerAndMetadataCannotChange(t *testing.T) {
	for _, change := range []string{"owner", "replace-same-bytes", "remove", "absent-to-store", "source-file", "source-directory", "library-directory"} {
		t.Run(change, func(t *testing.T) {
			if runtime.GOOS == "windows" {
				t.Skip("Windows sharing denies replacement; requires Windows runtime suite")
			}
			var calls, releases atomic.Int32
			m, req, _ := setup(t, func(context.Context, RunRequest, Hooks) (*devices.InstallResult, error) {
				calls.Add(1)
				return nil, nil
			})
			if change == "source-directory" {
				sub := filepath.Join(m.opts.Library, "nested")
				if err := os.Mkdir(sub, 0o700); err != nil {
					t.Fatal(err)
				}
				req.IPA = filepath.Join(sub, "test.ipa")
				tinyIPA(t, req.IPA)
			}
			if change != "absent-to-store" {
				if err := downloads.WriteSidecar(req.IPA, downloads.Sidecar{Email: "captured@example.invalid"}); err != nil {
					t.Fatal(err)
				}
			}
			entered, resume := make(chan struct{}), make(chan struct{})
			m.opts.Authorize = func(ctx context.Context, sc downloads.Sidecar) (Authorization, error) {
				want := "captured@example.invalid"
				if change == "absent-to-store" {
					want = ""
				}
				if sc.Email != want {
					return Authorization{}, ErrConflict
				}
				close(entered)
				select {
				case <-resume:
				case <-ctx.Done():
					return Authorization{}, ctx.Err()
				}
				return Authorization{Release: func() { releases.Add(1) }}, nil
			}
			if _, err := m.Begin(context.Background(), req); err != nil {
				t.Fatal(err)
			}
			await(t, entered)
			switch change {
			case "owner", "absent-to-store":
				if err := downloads.WriteSidecar(req.IPA, downloads.Sidecar{Email: "changed@example.invalid"}); err != nil {
					t.Fatal(err)
				}
			case "replace-same-bytes":
				data, err := os.ReadFile(req.IPA + ".json")
				if err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(req.IPA+".json", req.IPA+".old"); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(req.IPA+".json", data, 0o600); err != nil {
					t.Fatal(err)
				}
			case "remove":
				if err := os.Remove(req.IPA + ".json"); err != nil {
					t.Fatal(err)
				}
			case "source-file":
				if err := os.Rename(req.IPA, req.IPA+".old"); err != nil {
					t.Fatal(err)
				}
				tinyIPA(t, req.IPA)
			case "source-directory":
				dir := filepath.Dir(req.IPA)
				if err := os.Rename(dir, dir+".old"); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(dir, 0o700); err != nil {
					t.Fatal(err)
				}
				tinyIPA(t, req.IPA)
			case "library-directory":
				if err := os.Rename(m.opts.Library, m.opts.Library+".old"); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(m.opts.Library, 0o700); err != nil {
					t.Fatal(err)
				}
				tinyIPA(t, req.IPA)
			}
			close(resume)
			status := waitTerminal(t, m, req.JobID)
			if status.Stage != Failed || status.Effect != "none" || status.Error.Code != "IPA_CHANGED" || calls.Load() != 0 || releases.Load() != 1 {
				t.Fatalf("changed source reached backend or leaked lease: %+v", status)
			}
		})
	}
}

func TestLibrarySymlinkCannotBindIPAToDifferentOwnersMetadata(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink fixture needs developer mode on Windows")
	}
	var calls atomic.Int32
	m, req, root := setup(t, func(context.Context, RunRequest, Hooks) (*devices.InstallResult, error) {
		calls.Add(1)
		return nil, nil
	})
	outside := filepath.Join(root, "outside")
	if err := os.Mkdir(outside, 0o700); err != nil {
		t.Fatal(err)
	}
	tinyIPA(t, filepath.Join(outside, "test.ipa"))
	link := filepath.Join(m.opts.Library, "nested")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	req.IPA = filepath.Join(link, "test.ipa")
	if _, err := m.Begin(context.Background(), req); err == nil || calls.Load() != 0 {
		t.Fatal("escaped directory reached backend")
	}
}

func TestSnapshotDirectoryReplacementCannotReachEffect(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows directory/file sharing needs Windows runtime suite")
	}
	var effects atomic.Int32
	m, req, _ := setup(t, func(ctx context.Context, input RunRequest, hooks Hooks) (*devices.InstallResult, error) {
		parent := filepath.Dir(input.IPA)
		if err := os.Rename(parent, parent+".old"); err != nil {
			return nil, err
		}
		if err := os.Mkdir(parent, 0o700); err != nil {
			return nil, err
		}
		tinyIPA(t, input.IPA) // Even an identical digest must not authorize another directory.
		if err := hooks.BeforeEffect(); err != nil {
			return nil, err
		}
		effects.Add(1)
		return &devices.InstallResult{OK: true}, nil
	})
	if _, err := m.Begin(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	status := waitTerminal(t, m, req.JobID)
	if status.Stage != Failed || status.Effect != "none" || status.Error.Code != "IPA_CHANGED" || effects.Load() != 0 {
		t.Fatal("snapshot directory substitution authorized")
	}
}
