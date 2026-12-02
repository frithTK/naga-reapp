package errors_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	rerr "restore/core/errors"
)

func testdata(name string) string {
	_, file, _, _ := runtime.Caller(0)
	b, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "testdata", name))
	if err != nil {
		panic(err)
	}
	return string(b)
}

func TestMapAppleFixtures(t *testing.T) {
	cases := []struct {
		file string
		hint rerr.AppleHint
		code string
	}{
		{"empty_songlist.txt", rerr.AppleHint{}, rerr.OwnedButNotServed},
		{"license_not_found.txt", rerr.AppleHint{}, rerr.AppNotOwned},
		{"failure_5002_unknown.txt", rerr.AppleHint{}, rerr.TransientStoreError},
		{"failure_5002_nla.txt", rerr.AppleHint{}, rerr.AppUnavailable},
		{"bad_login.txt", rerr.AppleHint{IsLogin: true}, rerr.Needs2FA},
		{"bad_login.txt", rerr.AppleHint{IsLogin: true, HadAuthCode: true}, rerr.BadCredentials},
		{"os_error_6.txt", rerr.AppleHint{IsLogin: true}, rerr.Needs2FA},
		{"code_eof.txt", rerr.AppleHint{IsLogin: true}, rerr.Needs2FA},
		{"sap_cache_denied.txt", rerr.AppleHint{IsLogin: true}, rerr.SAPCacheDenied},
		{"patch_is_dir.txt", rerr.AppleHint{}, rerr.Internal},
		{"app_not_found.txt", rerr.AppleHint{}, rerr.AppUnavailable},
		{"token_expired.txt", rerr.AppleHint{}, rerr.SessionExpired},
	}
	for _, tc := range cases {
		got := rerr.MapApple(testdata(tc.file), tc.hint)
		if got == nil {
			t.Fatalf("%s: expected %s, got nil", tc.file, tc.code)
		}
		if got.Code != tc.code {
			t.Errorf("%s: got %s want %s (%s)", tc.file, got.Code, tc.code, got.Message)
		}
		if strings.Contains(strings.ToLower(got.Message), "license already exists") {
			t.Errorf("%s: must not say license already exists: %s", tc.file, got.Message)
		}
	}
	got := rerr.MapApple(testdata("patch_is_dir.txt"), rerr.AppleHint{})
	if got == nil || !strings.Contains(got.Message, "папкой") {
		t.Fatalf("patch_is_dir should mention folder, got %+v", got)
	}
}

func TestMapDeviceFixtures(t *testing.T) {
	e := rerr.MapDevice(testdata("usbmuxd_refused.json"))
	if e == nil || e.Code != rerr.EnvMissingDeviceStack {
		t.Fatalf("usbmuxd: %+v", e)
	}
	if !strings.Contains(e.Hint, "usbmuxd") {
		t.Errorf("hint should mention usbmuxd: %s", e.Hint)
	}

	if e := rerr.MapDevice(testdata("agent_warn_ok.json")); e != nil {
		t.Errorf("agent warn is not a failure: %+v", e)
	}

	e = rerr.MapDevice(testdata("install_verification_failed.json"))
	if e == nil || e.Code != rerr.AccountMismatchOnDevice {
		t.Fatalf("verification: %+v", e)
	}

	e = rerr.MapDevice(testdata("install_invalid_sinf.json"))
	if e == nil || e.Code != rerr.InstallFailed {
		t.Fatalf("invalidsinf: %+v", e)
	}
	if !strings.Contains(e.Message, "подписи") {
		t.Fatalf("invalidsinf message: %s", e.Message)
	}
}

func TestRedactAuthInfo(t *testing.T) {
	raw := testdata("auth_info_with_password.json")
	out := rerr.Redact(raw)
	if strings.Contains(out, "SecretPass") || strings.Contains(out, "SECRETTOKEN") {
		t.Fatalf("secrets survived redact:\n%s", out)
	}
	if !strings.Contains(out, "user@example.com") {
		t.Errorf("email should remain: %s", out)
	}
	if !strings.Contains(out, `"password": "***"`) && !strings.Contains(out, `"password":"***"`) {
		t.Errorf("password key should stay with masked value: %s", out)
	}
}

func TestRedactVerboseToken(t *testing.T) {
	in := `X-Token: abcdef\npasswordToken=AwIAAA-plain\nCookie: mz_at_ssl=secret`
	out := rerr.Redact(in)
	if strings.Contains(out, "abcdef") || strings.Contains(out, "AwIAAA-plain") || strings.Contains(out, "mz_at_ssl=secret") {
		t.Fatalf("token leaked: %s", out)
	}
}

func TestRedactArgs(t *testing.T) {
	in := "ipatool auth login --email a@b.c --password 'secret' --auth-code 123456"
	out := rerr.Redact(in)
	if strings.Contains(out, "secret") || strings.Contains(out, "123456") {
		t.Fatalf("args leaked: %s", out)
	}
}

func TestEJSONUsesWireKeys(t *testing.T) {
	e := rerr.New(rerr.SessionExpired, "нужно войти снова").WithRaw("token expired")
	b, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if !strings.Contains(s, `"code":`) || strings.Contains(s, `"Code":`) {
		t.Fatalf("want lowercase code, got %s", s)
	}
	if !strings.Contains(s, `"message":`) {
		t.Fatalf("want message, got %s", s)
	}
}

func TestMapApple403IsNot5002(t *testing.T) {
	got := rerr.MapApple("unexpected status code: 403", rerr.AppleHint{})
	if got.Code != rerr.StoreForbidden {
		t.Fatalf("403: %s", got.Code)
	}
	owned := rerr.MapApple("failureType = 9610", rerr.AppleHint{})
	if owned.Code != rerr.AppNotOwned {
		t.Fatalf("9610: %s", owned.Code)
	}
}
