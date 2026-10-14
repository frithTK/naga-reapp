package service

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"restore/core/devices"
	"restore/core/env"
	"restore/core/jobs"
	"restore/core/rpc"
)

type fakeDeviceBackend struct {
	mu        sync.Mutex
	targets   []devices.Target
	methods   []string
	installed devices.InstallRequest
}

func (b *fakeDeviceBackend) call(method string, target devices.Target) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.methods = append(b.methods, method)
	b.targets = append(b.targets, target)
}
func (*fakeDeviceBackend) Capabilities() devices.Capabilities {
	return devices.Capabilities{Backend: "fixture", Install: true}
}
func (b *fakeDeviceBackend) Snapshot(context.Context) ([]devices.Device, error) {
	b.call("snapshot", devices.Target{})
	return []devices.Device{}, nil
}
func (b *fakeDeviceBackend) Info(_ context.Context, target devices.Target) (*devices.Info, error) {
	b.call("info", target)
	return &devices.Info{Device: devices.Device{UDID: target.UDID, ProductVersion: "27.0"}}, nil
}
func (b *fakeDeviceBackend) Apps(_ context.Context, target devices.Target, _ bool) ([]devices.App, error) {
	b.call("apps", target)
	return []devices.App{{BundleID: "com.naga.test", Version: "1.0"}}, nil
}
func (b *fakeDeviceBackend) Uninstall(_ context.Context, target devices.Target, _ string) error {
	b.call("uninstall", target)
	return nil
}
func (*fakeDeviceBackend) Watch(context.Context) (<-chan devices.DeviceEvent, error) { return nil, nil }
func (b *fakeDeviceBackend) Install(_ context.Context, req devices.InstallRequest, h *devices.InstallHooks) (*devices.InstallResult, error) {
	b.call("install", req.Target)
	b.mu.Lock()
	b.installed = req
	b.mu.Unlock()
	if err := h.BeforeCommand(); err != nil {
		return nil, err
	}
	if err := h.CommandConfirmed(); err != nil {
		return nil, err
	}
	return &devices.InstallResult{OK: true}, nil
}

func TestServiceUsesDeviceBackendForAllDeviceOperations(t *testing.T) {
	root := t.TempDir()
	lib := filepath.Join(root, "ipa")
	if err := os.Mkdir(lib, 0o700); err != nil {
		t.Fatal(err)
	}
	backend := &fakeDeviceBackend{}
	srv := rpc.NewServer(nil)
	s := New(env.Paths{StateDir: root, IPADir: lib}, nil, srv, nil, backend)
	defer func() { srv.Stop(); s.Close() }()
	target := devices.Target{UDID: "synthetic-device", Transport: devices.TransportUSB}
	data := params(t, target)
	if _, err := s.deviceList(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.deviceInfo(context.Background(), data); err != nil {
		t.Fatal(err)
	}
	if _, err := s.deviceApps(context.Background(), data); err != nil {
		t.Fatal(err)
	}
	if _, err := s.deviceUninstall(context.Background(), params(t, map[string]any{"udid": target.UDID, "transport": "usb", "bundle_id": "com.naga.test"})); err != nil {
		t.Fatal(err)
	}
	path := serviceIPA(t, lib)
	if _, err := s.appFit(context.Background(), params(t, map[string]any{"udid": target.UDID, "transport": "usb", "ipa_path": path})); err != nil {
		t.Fatal(err)
	}
	req := jobs.Request{JobID: "backend-task", UDID: target.UDID, Transport: target.Transport, IPA: path, Bundle: "com.naga.test"}
	if _, err := s.installBegin(context.Background(), params(t, req)); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	status, err := s.InstallJobs.Wait(ctx, req.JobID)
	if err != nil || status.Stage != jobs.Done || status.Transport != devices.TransportUSB {
		t.Fatal("job did not use interface")
	}
	backend.mu.Lock()
	defer backend.mu.Unlock()
	if len(backend.methods) != 6 {
		t.Fatalf("device calls: %d", len(backend.methods))
	}
	for i, targetSeen := range backend.targets {
		if i > 0 && targetSeen != target {
			t.Fatal("RPC target lost transport")
		}
	}
	if backend.installed.IPA == path || filepath.Base(backend.installed.IPA) != "package.ipa" {
		t.Fatal("backend did not receive private snapshot")
	}
}
