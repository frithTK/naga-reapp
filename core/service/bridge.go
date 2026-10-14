package service

import (
	"context"
	"encoding/json"
	"time"

	"restore/core/bridge"
	"restore/core/rpc"
)

// Diagnostic requests are explicit. Legacy install.start remains on go-ios;
// a successful bridge handshake does not enable untested install/auth paths.
func (s *Service) bridgePing(_ context.Context, _ json.RawMessage) (any, error) {
	var info bridge.Info
	var err error = bridge.ErrUnavailable
	if s.AppleBridge != nil {
		info, err = s.AppleBridge.Start(s.RPC.Context())
	}
	if err != nil {
		e := bridge.DomainError(err)
		return map[string]any{"available": false, "capabilities": disabledBridgeCapabilities(), "error": map[string]string{"code": e.Code, "message": e.Message}}, nil
	}
	capabilities := disabledBridgeCapabilities()
	capabilities["device_probe"] = info.Capabilities["device_probe"]
	return map[string]any{"available": true, "protocol_version": info.ProtocolVersion, "upstream_revision": info.UpstreamRevision, "capabilities": capabilities}, nil
}

func disabledBridgeCapabilities() map[string]bool {
	return map[string]bool{"device_probe": false, "install": false, "upgrade": false, "device_events": false, "developer_auth": false, "sms": false, "sign": false, "local_anisette": false}
}

func bridgeRPCError(err error) error {
	e := bridge.DomainError(err)
	return &rpc.Error{Code: e.Code, Message: e.Message}
}

func (s *Service) bridgeDeviceProbe(ctx context.Context, _ json.RawMessage) (any, error) {
	if s.AppleBridge == nil {
		return nil, bridgeRPCError(bridge.ErrUnavailable)
	}
	info, err := s.AppleBridge.Start(s.RPC.Context())
	if err != nil {
		return nil, bridgeRPCError(err)
	}
	if !info.Capabilities["device_probe"] {
		return nil, bridgeRPCError(bridge.ErrUnavailable)
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	// Typed result prevents device/account identifiers from passing through.
	var result struct {
		Transport         string `json:"transport"`
		Handshake         bool   `json:"handshake"`
		AFC               bool   `json:"afc"`
		InstallationProxy bool   `json:"installation_proxy"`
	}
	if err := s.AppleBridge.Call(ctx, "device.probe", nil, &result); err != nil {
		return nil, bridgeRPCError(err)
	}
	if result.Transport != "usb" || !result.Handshake || !result.AFC || !result.InstallationProxy {
		return nil, bridgeRPCError(bridge.ErrProtocol)
	}
	return result, nil
}
