package apple

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	rerr "restore/core/errors"
	"restore/core/execx"
)

func testdata(name string) string {
	_, file, _, _ := runtime.Caller(0)
	b, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "testdata", name))
	if err != nil {
		panic(err)
	}
	return string(b)
}

func TestClassifyLoginNeeds2FA(t *testing.T) {
	res := execx.Result{Stdout: testdata("bad_login.txt"), Code: 1}
	got, err := classifyLogin(res, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != "needs_2fa" {
		t.Fatalf("state %s", got.State)
	}
}

func TestClassifyLoginBadCode(t *testing.T) {
	res := execx.Result{Stdout: testdata("bad_login.txt"), Code: 1}
	_, err := classifyLogin(res, true)
	if err == nil {
		t.Fatal("expected error")
	}
	e, ok := err.(*rerr.E)
	if !ok || e.Code != rerr.BadCredentials {
		t.Fatalf("got %#v", err)
	}
}

func TestClassifyLoginCodeEOFIs2FA(t *testing.T) {
	res := execx.Result{Stderr: testdata("code_eof.txt"), Code: 1}
	got, err := classifyLogin(res, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != "needs_2fa" {
		t.Fatalf("state %s", got.State)
	}
}

func TestClassifyLoginOsError6Is2FA(t *testing.T) {
	res := execx.Result{Stderr: testdata("os_error_6.txt"), Code: 1}
	got, err := classifyLogin(res, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != "needs_2fa" {
		t.Fatalf("state %s err %v", got.State, err)
	}
}
