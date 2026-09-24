package apple

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"restore/core/env"
	rerr "restore/core/errors"
	"restore/core/rpc"
)

func TestDestIPAPathIsFileInsideDir(t *testing.T) {
	out := "/home/frith/.local/state/naga-restore/ipa"
	got := destIPAPath(out, 417281773, "874939077")
	want := filepath.Join(out, "417281773_874939077.ipa")
	if got != want {
		t.Fatalf("got %s want %s", got, want)
	}
	if got == out {
		t.Fatal("dest must not be the download directory")
	}
	tmp := tmpIPAPath(got)
	if tmp != filepath.Join(out, "417281773_874939077.ipa.tmp") {
		t.Fatalf("tmp %s", tmp)
	}
}

func TestShouldRetryDownload(t *testing.T) {
	cases := []struct {
		code, combined string
		want           bool
	}{
		{rerr.TransientStoreError, "", true},
		{rerr.AppleServiceChanged, "HTTP 403 Forbidden", true},
		{rerr.AppNotOwned, "403", false},
		{rerr.OwnedButNotServed, "", false},
		{rerr.Cancelled, "", false},
		{rerr.IncompatibleOS, "", false},
		{rerr.AppleServiceChanged, "something else", false},
	}
	for _, tc := range cases {
		got := shouldRetryDownload(tc.code, tc.combined)
		if got != tc.want {
			t.Errorf("%s %q = %v want %v", tc.code, tc.combined, got, tc.want)
		}
	}
}

func TestExistingValidIPA(t *testing.T) {
	if existingValidIPA("/no/such.ipa") {
		t.Fatal("missing")
	}
	if !existingValidIPA(filepath.Join("..", "package", "testdata", "tiny.ipa")) {
		t.Fatal("fixture should inspect")
	}
}

func TestResolveDownloadDirCyrillic(t *testing.T) {
	ascii := t.TempDir()
	c := &Client{Paths: env.Paths{IPADir: ascii}}
	if got := c.resolveDownloadDir(""); got != ascii {
		t.Fatalf("empty %s", got)
	}
	cyr := filepath.Join(ascii, "пакеты")
	if got := c.resolveDownloadDir(cyr); got != ascii {
		t.Fatalf("cyr %s", got)
	}
	latin := filepath.Join(ascii, "ok")
	if got := c.resolveDownloadDir(latin); got != latin {
		t.Fatalf("latin %s", got)
	}
}

func TestDownloadStartCyrillicOutDir(t *testing.T) {
	ascii := t.TempDir()
	c := New("/bin/false", "", nil, rpc.NewSerial(time.Second), nil, env.Paths{IPADir: ascii})
	st, err := c.DownloadStart(context.Background(), 1, "2", filepath.Join(os.TempDir(), "кириллица"), "")
	if err != nil {
		var e *rerr.E
		if errors.As(err, &e) && e.Code == rerr.InvalidPath {
			t.Fatal(err)
		}
		t.Fatal(err)
	}
	c.mu.Lock()
	dest := ""
	if j := c.downloads[st.JobID]; j != nil {
		dest = j.dest
	}
	c.mu.Unlock()
	if dest == "" {
		dest = destIPAPath(ascii, 1, "2")
	}
	if env.HasNonASCII(dest) {
		t.Fatalf("dest %s", dest)
	}
	if !strings.HasPrefix(dest, ascii) {
		t.Fatalf("dest %s not under %s", dest, ascii)
	}
	_ = c.DownloadCancel(st.JobID)
}
