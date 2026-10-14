package service

import (
	"context"
	"testing"

	"restore/core/bridge"
	"restore/core/rpc"
)

func TestUnavailableBridgeLeavesCapabilitiesDisabled(t *testing.T) {
	s := &Service{RPC: rpc.NewServer(nil)}
	out, err := s.bridgePing(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	m := out.(map[string]any)
	if m["available"] != false {
		t.Fatal("missing bridge reported available")
	}
	for name, enabled := range m["capabilities"].(map[string]bool) {
		if enabled {
			t.Fatalf("enabled %s without bridge", name)
		}
	}
	s.AppleBridge = bridge.New("/naga-test/missing-bridge", bridge.Options{})
	out, err = s.bridgePing(context.Background(), nil)
	if err != nil || out.(map[string]any)["available"] != false {
		t.Fatalf("bad path: %v", err)
	}
	if _, err := s.bridgeDeviceProbe(context.Background(), nil); err == nil {
		t.Fatal("probe succeeded without bridge")
	}
}
