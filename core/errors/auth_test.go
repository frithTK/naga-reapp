package errors_test

import (
	"fmt"
	"testing"

	rerr "restore/core/errors"
)

func TestBagTimeoutIsRetryable(t *testing.T) {
	out := "Error: failed to fetch bag\nCaused by:\n    0: error decoding response body\n    2: operation timed out"
	e := rerr.MapApple(out, rerr.AppleHint{IsLogin: true})
	if e.Code != rerr.AppleAuthUnavailable || !e.Retryable {
		t.Fatalf("%v", e)
	}
}

func TestEmptyAuthenticationResponseIsRetryable(t *testing.T) {
	for _, status := range []int{204, 404, 429, 500, 502, 503} {
		out := fmt.Sprintf("Error: login failed\nCaused by:\n    unexpected response: empty response (HTTP %d)", status)
		for _, hadCode := range []bool{false, true} {
			e := rerr.MapApple(out, rerr.AppleHint{IsLogin: true, HadAuthCode: hadCode})
			if e.Code != rerr.AppleAuthUnavailable || !e.Retryable {
				t.Fatalf("HTTP %d: got %v", status, e)
			}
		}
	}
}

func TestEmptyAuthenticationMappingDoesNotHideOtherFailures(t *testing.T) {
	for _, tc := range []struct {
		out  string
		hint rerr.AppleHint
		code string
	}{
		{"empty response (HTTP 204 No Content)", rerr.AppleHint{}, rerr.AppleServiceChanged},
		{"empty response (HTTP 403 Forbidden)", rerr.AppleHint{IsLogin: true}, rerr.StoreForbidden},
		{"login rejected", rerr.AppleHint{IsLogin: true, HadAuthCode: true}, rerr.BadCredentials},
		{"empty songList", rerr.AppleHint{}, rerr.OwnedButNotServed},
		{"auth response status status=404\nauth response status status=200\nlogin rejected", rerr.AppleHint{IsLogin: true}, rerr.Needs2FA},
	} {
		if got := rerr.MapApple(tc.out, tc.hint); got.Code != tc.code {
			t.Fatalf("want %s, got %v", tc.code, got)
		}
	}
}

func TestMalformedAuthenticationResponseWithKnownHTTPStatus(t *testing.T) {
	for _, out := range []string{
		"DEBUG auth response status status=404 Not Found\nError: login failed\nCaused by: plist parse failed",
		"DEBUG auth response status \x1b[3mstatus\x1b[0m\x1b[2m=\x1b[0m204 No Content\nError: login failed",
	} {
		if got := rerr.MapApple(out, rerr.AppleHint{IsLogin: true}); got.Code != rerr.AppleAuthUnavailable {
			t.Fatalf("got %v", got)
		}
	}
}
