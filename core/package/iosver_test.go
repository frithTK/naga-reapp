package ipa

import "testing"

func TestTooNew(t *testing.T) {
	cases := []struct {
		min, device string
		want        bool
	}{
		{"17.6", "17.6", false},
		{"17.6", "17.5.1", true},
		{"17.6.0", "17.6", false},
		{"12", "12.0.0", false},
		{"18.0", "27.0", false},
		{"17.6.1", "17.6", true},
		{"", "27.0", false},
		{"17.6", "", false},
		{"garbage", "27.0", false},
		{"99.0", "27.0", true},
	}
	for _, tc := range cases {
		got := TooNew(tc.min, tc.device)
		if got != tc.want {
			t.Errorf("TooNew(%q, %q)=%v want %v", tc.min, tc.device, got, tc.want)
		}
	}
}
