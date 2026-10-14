package errors_test

import (
	rerr "restore/core/errors"
	"testing"
)

func TestDeviceListEOFBelongsToConnectionService(t *testing.T) {
	for _, output := range []string{
		`{"level":"error","msg":"failed getting device list","err":"Failed getting devicelist: EOF"}`,
		`failed getting devicelist: unexpected EOF`,
		`failed getting device list: connection reset by peer`,
	} {
		got := rerr.MapDevice(output)
		if got == nil || got.Code != rerr.EnvMissingDeviceStack || !got.Retryable {
			t.Fatalf("discovery transport failure classified as installation: %+v", got)
		}
	}
	got := rerr.MapDevice(`{"level":"error","msg":"installation failed","err":"EOF"}`)
	if got == nil || got.Code != rerr.InstallFailed {
		t.Fatalf("actual installation failure was hidden: %+v", got)
	}
}
