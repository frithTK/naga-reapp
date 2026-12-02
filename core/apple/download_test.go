package apple

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"restore/core/env"
	rerr "restore/core/errors"
	"restore/core/rpc"
)

// The download worker logs concurrently with the polling assertion.
type lockedLogBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (b *lockedLogBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.Write(p)
}
func (b *lockedLogBuffer) String() string { b.mu.Lock(); defer b.mu.Unlock(); return b.buffer.String() }

func TestParseSearchPriceKnown(t *testing.T) {
	free := parseSearch(`[{"id":1,"price":0,"bundleId":"a.free"}]`)
	if len(free) != 1 || !free[0].PriceKnown || free[0].Price != 0 {
		t.Fatalf("free %+v", free)
	}
	missing := parseSearch(`[{"id":2,"bundleId":"a.gone"}]`)
	if len(missing) != 1 || missing[0].PriceKnown || missing[0].Price != 0 {
		t.Fatalf("missing %+v", missing)
	}
	paid := parseSearch(`[{"id":3,"price":4.99}]`)
	if len(paid) != 1 || !paid[0].PriceKnown || paid[0].Price != 4.99 {
		t.Fatalf("paid %+v", paid)
	}
}

func TestClaimLicenseRefusesPaidAndUnknown(t *testing.T) {
	c := New("/bin/false", "x", nil, rpc.NewSerial(time.Second), nil, env.Paths{})
	ctx := context.Background()
	for _, tc := range []struct {
		known  bool
		price  float64
		bundle string
	}{
		{true, 4.99, "a.paid"},
		{false, 0, "a.unknown"},
		{true, 0, ""},
	} {
		err := c.ClaimLicense(ctx, 1, tc.bundle, tc.known, tc.price)
		if err == nil || !strings.Contains(err.Error(), "нужна прежняя покупка") {
			t.Fatalf("%+v %v", tc, err)
		}
	}
}

func TestDownloadArgsIncludePurchase(t *testing.T) {
	c := New("ipatool", "secret", nil, rpc.NewSerial(time.Second), nil, env.Paths{})
	versioned := strings.Join(c.downloadArgs(42, "887160195", filepath.Join("ipa", "42.ipa")), " ")
	if !strings.Contains(versioned, "download") || !strings.Contains(versioned, "--purchase") || !strings.Contains(versioned, "--version-id 887160195") {
		t.Fatal(versioned)
	}
	latest := strings.Join(c.downloadArgs(42, "", filepath.Join("ipa", "42.ipa")), " ")
	if !strings.Contains(latest, "--purchase") || strings.Contains(latest, "--version-id") {
		t.Fatal(latest)
	}
}

func TestClaimLicensePurchaseArgs(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "args.log")
	bin := writeTool(t, "#!/bin/sh\necho \"$@\" >> "+logPath+"\nexit 0\n")
	c := New(bin, "x", nil, rpc.NewSerial(time.Second), nil, env.Paths{})
	if err := c.ClaimLicense(context.Background(), 9, "com.naga.free", true, 0); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	line := string(b)
	if !strings.Contains(line, "purchase") || !strings.Contains(line, "--bundle-identifier") || !strings.Contains(line, "com.naga.free") {
		t.Fatalf("args %s", line)
	}
	if strings.Contains(line, "download") || strings.Contains(line, "--purchase") {
		t.Fatalf("must not download %s", line)
	}
}

func TestClaimLicenseAlreadyOwned(t *testing.T) {
	bin := writeTool(t, "#!/bin/sh\necho 'license already exists' >&2\nexit 1\n")
	c := New(bin, "x", nil, rpc.NewSerial(time.Second), nil, env.Paths{})
	if err := c.ClaimLicense(context.Background(), 9, "com.naga.free", true, 0); err != nil {
		t.Fatal(err)
	}
}

func TestClaimLicense5002IsNotOwned(t *testing.T) {
	bin := writeTool(t, "#!/bin/sh\necho 'failureType 5002 license already exists' >&2\nexit 1\n")
	c := New(bin, "x", nil, rpc.NewSerial(time.Second), nil, env.Paths{})
	err := c.ClaimLicense(context.Background(), 9, "com.naga.free", true, 0)
	if err == nil {
		t.Fatal("5002 must stay an error")
	}
	if strings.Contains(strings.ToLower(err.Error()), "license already exists") {
		t.Fatal(err)
	}
}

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
	c := New(downloadTool(t, "#!/bin/sh\nexit 1\n"), "", nil, rpc.NewSerial(time.Second), nil, env.Paths{IPADir: ascii})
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

func writeTool(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "tool.sh")
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func downloadTool(t *testing.T, body string) string {
	t.Helper()
	status := "case \" $* \" in *\" auth info \"*) echo '{\"email\":\"synthetic@example.invalid\"}'; exit 0 ;; esac\n"
	return writeTool(t, strings.Replace(body, "#!/bin/sh\n", "#!/bin/sh\n"+status, 1))
}

func waitFile(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if st, err := os.Stat(path); err == nil && st.Size() > 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("missing %s", path)
}

func TestPauseKeepsTmp(t *testing.T) {
	dir := t.TempDir()
	bin := downloadTool(t, "#!/bin/sh\ncase \" $* \" in *\" download \"*) ;; *) exit 0 ;; esac\nout=\nprev=\nfor a in \"$@\"; do\n  if [ \"$prev\" = \"-o\" ]; then out=$a; fi\n  prev=$a\ndone\ntmp=${out%.ipa}.ipa.tmp\nprintf aaaa > \"$tmp\"\necho \"Downloading to $tmp\" >&2\nsleep 60\n")
	c := New(bin, "x", nil, rpc.NewSerial(time.Second), func(string, any) {}, env.Paths{IPADir: dir})
	st, err := c.DownloadStart(context.Background(), 9, "8", dir, "")
	if err != nil {
		t.Fatal(err)
	}
	tmp := tmpIPAPath(destIPAPath(dir, 9, "8"))
	waitFile(t, tmp)
	if err := c.Logout(context.Background()); err != ErrAccountBusy {
		t.Fatal("running download lost its account lock")
	}
	if err := c.DownloadPause(st.JobID); err != nil {
		t.Fatal(err)
	}
	if err := c.Logout(context.Background()); err != ErrAccountBusy {
		t.Fatal("paused download lost its account lock")
	}
	b, err := os.ReadFile(tmp)
	if err != nil || string(b) != "aaaa" {
		t.Fatalf("tmp %q %v", b, err)
	}
	n := 0
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.Contains(e.Name(), "9_8") {
			n++
		}
	}
	if n != 2 { // Partial package and its owner metadata.
		t.Fatalf("files %d", n)
	}
	_ = c.DownloadCancel(st.JobID)
	if err := c.Logout(context.Background()); err != nil {
		t.Fatal("cancelled download retained account lock")
	}
}

func TestCancelKeepsFinishedIPA(t *testing.T) {
	dir := t.TempDir()
	bin := downloadTool(t, "#!/bin/sh\ncase \" $* \" in *\" download \"*) ;; *) exit 0 ;; esac\nout=\nprev=\nfor a in \"$@\"; do\n  if [ \"$prev\" = \"-o\" ]; then out=$a; fi\n  prev=$a\ndone\ntmp=${out%.ipa}.ipa.tmp\nprintf aaaa > \"$tmp\"\necho \"Downloading to $tmp\" >&2\nsleep 60\n")
	c := New(bin, "x", nil, rpc.NewSerial(time.Second), func(string, any) {}, env.Paths{IPADir: dir})
	st, err := c.DownloadStart(context.Background(), 9, "8", dir, "")
	if err != nil {
		t.Fatal(err)
	}
	dest := destIPAPath(dir, 9, "8")
	tmp := tmpIPAPath(dest)
	waitFile(t, tmp)
	if err := os.WriteFile(dest, []byte("finished-ipa"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := c.DownloadCancel(st.JobID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(tmp); !os.IsNotExist(err) {
		t.Fatal("tmp left")
	}
	b, err := os.ReadFile(dest)
	if err != nil || string(b) != "finished-ipa" {
		t.Fatalf("ipa %q %v", b, err)
	}
}

func TestRetryUsesSameOutput(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "args.log")
	bin := downloadTool(t, "#!/bin/sh\ncase \" $* \" in *\" download \"*) ;; *) exit 0 ;; esac\necho \"$@\" >> "+logPath+"\nexit 1\n")
	var buf lockedLogBuffer
	c := New(bin, "x", slog.New(slog.NewTextHandler(&buf, nil)), rpc.NewSerial(time.Second), func(string, any) {}, env.Paths{IPADir: dir})
	if _, err := c.DownloadStart(context.Background(), 9, "8", dir, ""); err != nil {
		t.Fatal(err)
	}
	want := destIPAPath(dir, 9, "8")
	deadline := time.Now().Add(4 * time.Second)
	var lines []string
	for time.Now().Before(deadline) {
		b, _ := os.ReadFile(logPath)
		lines = strings.FieldsFunc(string(b), func(r rune) bool { return r == '\n' })
		if strings.Contains(buf.String(), "качаем заново") && len(lines) >= 2 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !strings.Contains(buf.String(), "качаем заново") {
		t.Fatalf("log %s", buf.String())
	}
	if len(lines) < 2 {
		t.Fatalf("attempts %d", len(lines))
	}
	for _, line := range lines {
		out := argValue(line, "-o")
		if out != want {
			t.Fatalf("output %s", out)
		}
		if strings.HasSuffix(out, ".ipa.tmp") {
			t.Fatal("tmp passed as -o")
		}
	}
}

func argValue(line, name string) string {
	parts := strings.Fields(line)
	for i, p := range parts {
		if p == name && i+1 < len(parts) {
			return parts[i+1]
		}
	}
	return ""
}
