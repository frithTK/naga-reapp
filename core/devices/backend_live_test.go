//go:build linux

package devices

import (
	"context"
	"os"
	"testing"
	"time"

	"restore/core/rpc"
)

// Opt-in, strictly read-only. Never log CLI output, pairing data or device IDs.
func TestGoIOSBackendReadOnlyLive(t *testing.T) {
	if os.Getenv("NAGA_STRICT_DEVICE_PROBE") != "1" {
		t.Skip("live device probe disabled")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	network, address := targetMuxUpstream()
	entries, err := listMux(ctx, network, address)
	if err != nil {
		t.Fatal("READ_ONLY_MUX_UNAVAILABLE")
	}
	var target Target
	for _, entry := range entries {
		props, _ := entry["Properties"].(map[string]any)
		if props["ConnectionType"] == "USB" {
			target.UDID, _ = props["SerialNumber"].(string)
			target.Transport = TransportUSB
			break
		}
	}
	if target.UDID == "" {
		t.Fatal("READ_ONLY_USB_DEVICE_NOT_FOUND")
	}
	backend := NewGoIOSBackend(&Client{Bin: "/home/frith/projects/restore/tools/bin/ios", Queue: rpc.NewSerial(0)})
	info, err := backend.Info(ctx, target)
	if err != nil || info == nil || info.UDID != target.UDID || info.Network || info.ProductVersion == "" {
		t.Fatal("READ_ONLY_SCOPED_INFO_FAILED")
	}
	if info.BatteryPercent == nil || info.DiskTotal == nil {
		t.Logf("battery_present=%t disk_present=%t", info.BatteryPercent != nil, info.DiskTotal != nil)
		t.Fatal("READ_ONLY_SCOPED_EXTRAS_FAILED")
	}
	t.Log("Scoped USB info/battery/disk succeeded; no installation or pairing mutation")
}
