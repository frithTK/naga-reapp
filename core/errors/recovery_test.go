package errors

import "testing"

func TestRecoveryErrorsKeepDistinctActions(t *testing.T) {
	for _, tc := range []struct{ output, code string }{
		{"download recovery session expired", SessionExpired},
		{"download recovery device verification required (1008)", "STORE_DEVICE_VERIFICATION_REQUIRED"},
		{"download recovery terms acceptance required (3038)", "STORE_TERMS_REQUIRED"},
		{"download recovery helper unavailable", "STORE_RECOVERY_UNAVAILABLE"},
		{"download recovery authorization timeout", "STORE_RECOVERY_FAILED"},
		{"recovery delivery identity mismatch", "STORE_DELIVERY_MISMATCH"},
		{"failed to patch IPA: recovery package version mismatch", "STORE_DELIVERY_MISMATCH"},
		{"download recovery Apple store error (5002)", TransientStoreError},
		{"empty songList after download recovery", OwnedButNotServed},
	} {
		result := MapApple(tc.output, AppleHint{})
		if result.Code != tc.code {
			t.Errorf("%q: got %s, want %s", tc.output, result.Code, tc.code)
		}
	}
}
