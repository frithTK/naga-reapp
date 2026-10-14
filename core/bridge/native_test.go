//go:build linux

package bridge

import (
	"context"
	"os"
	"testing"
	"time"
)

// Opt-in smoke test against Swift; ordinary unit tests never touch USB.
func TestNativeBridge(t *testing.T) {
	bin := os.Getenv("NAGA_BRIDGE_TEST_BINARY")
	if bin == "" {
		t.Skip("set NAGA_BRIDGE_TEST_BINARY to the built Swift bridge")
	}
	owner, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	c := New(bin, Options{})
	defer c.Close()
	info, err := c.Start(owner)
	if err != nil {
		t.Fatal(DomainError(err))
	}
	if !info.Capabilities["device_probe"] {
		t.Fatal("native probe capability missing")
	}
	for _, name := range []string{"install", "upgrade", "developer_auth", "sign", "local_anisette"} {
		if info.Capabilities[name] {
			t.Fatal("untested capability enabled")
		}
	}
	if os.Getenv("NAGA_BRIDGE_TEST_PROBE") != "1" {
		return
	}
	ctx, stop := context.WithTimeout(owner, 30*time.Second)
	defer stop()
	var result struct {
		Transport string `json:"transport"`
		Handshake bool   `json:"handshake"`
		AFC       bool   `json:"afc"`
		Proxy     bool   `json:"installation_proxy"`
	}
	if err := c.Call(ctx, "device.probe", nil, &result); err != nil {
		t.Fatal(DomainError(err))
	}
	if result.Transport != "usb" || !result.Handshake || !result.AFC || !result.Proxy {
		t.Fatal("native USB probe did not open all services")
	}
}
