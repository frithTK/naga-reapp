package devices

import (
	"context"
	rerr "restore/core/errors"
	"testing"
)

func TestDiscoveryDoesNotStartServiceWithoutUSBPhone(t *testing.T) {
	starts, lists := 0, 0
	devices, err := listWithStackRecovery(context.Background(), func(context.Context) ([]Device, error) {
		lists++
		return nil, rerr.MapDevice(`failed getting device list: Failed getting devicelist: EOF`)
	}, func() bool { return false }, func(context.Context) error { starts++; return nil })
	if err != nil || len(devices) != 0 || starts != 0 || lists != 1 {
		t.Fatalf("unexpected recovery: %v %d %d", err, starts, lists)
	}
}

func TestDiscoveryRecoversServiceWhenUSBPhoneIsPresent(t *testing.T) {
	starts, lists := 0, 0
	devices, err := listWithStackRecovery(context.Background(), func(context.Context) ([]Device, error) {
		lists++
		if lists == 1 {
			return nil, rerr.MapDevice(`failed getting device list: EOF`)
		}
		return []Device{{UDID: "synthetic-phone"}}, nil
	}, func() bool { return true }, func(context.Context) error { starts++; return nil })
	if err != nil || len(devices) != 1 || starts != 1 || lists != 2 {
		t.Fatalf("recovery failed: %v %d %d", err, starts, lists)
	}
}

func TestDiscoveryKeepsServiceFailureWhenUSBPhoneIsPresent(t *testing.T) {
	_, err := listWithStackRecovery(context.Background(), func(context.Context) ([]Device, error) {
		return nil, rerr.MapDevice(`failed getting device list: EOF`)
	}, func() bool { return true }, func(context.Context) error { return nil })
	if e, ok := err.(*rerr.E); !ok || e.Code != rerr.EnvMissingDeviceStack {
		t.Fatal("connection failure was hidden", err)
	}
}
