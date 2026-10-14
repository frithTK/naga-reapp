package jobs

import (
	"context"
	"path/filepath"
	"sync/atomic"
	"testing"

	"restore/core/devices"
)

func TestTransportIsPartOfIntentAndReplayIdentity(t *testing.T) {
	entered := make(chan RunRequest, 1)
	m, req, _ := setup(t, func(ctx context.Context, input RunRequest, _ Hooks) (*devices.InstallResult, error) {
		entered <- input
		<-ctx.Done()
		return nil, ctx.Err()
	})
	req.Transport = devices.TransportUSB
	ack, err := m.Begin(context.Background(), req)
	if err != nil || ack.Transport != devices.TransportUSB {
		t.Fatal("transport missing from ack")
	}
	input := <-entered
	if input.Transport != devices.TransportUSB || input.UDID != req.UDID {
		t.Fatal("runner target changed")
	}
	other := req
	other.Transport = devices.TransportNetwork
	if _, err := m.Begin(context.Background(), other); err != ErrConflict {
		t.Fatal("transport not included in fingerprint")
	}
	other.JobID = "other-route-same-phone"
	if _, err := m.Begin(context.Background(), other); err != ErrDeviceBusy {
		t.Fatal("transports bypassed per-phone reservation")
	}
	_, _ = m.Cancel(req.JobID)
	if status := waitTerminal(t, m, req.JobID); status.Transport != devices.TransportUSB {
		t.Fatal("status target changed")
	}
}

func TestReconcileAfterRestartUsesSavedTransportWithoutInstall(t *testing.T) {
	entered := make(chan struct{})
	m, req, root := setup(t, func(ctx context.Context, _ RunRequest, h Hooks) (*devices.InstallResult, error) {
		if err := h.BeforeEffect(); err != nil {
			return nil, err
		}
		close(entered)
		<-ctx.Done()
		return nil, ctx.Err()
	})
	req.Transport = devices.TransportNetwork
	if _, err := m.Begin(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	await(t, entered)
	m.Close()
	var installs atomic.Int32
	var observed devices.Target
	recovered, err := New(context.Background(), filepath.Join(root, "jobs"), Options{Library: m.opts.Library,
		Run: func(context.Context, RunRequest, Hooks) (*devices.InstallResult, error) {
			installs.Add(1)
			return nil, nil
		},
		Reconcile: func(_ context.Context, target devices.Target, _ string) (Observation, error) {
			observed = target
			return Observation{Present: true, Version: "1.0"}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer recovered.Close()
	status, err := recovered.Reconcile(context.Background(), req.JobID)
	if err != nil || status.Stage != Interrupted || status.Transport != devices.TransportNetwork {
		t.Fatal("recovery lost transport")
	}
	if observed.UDID != req.UDID || observed.Transport != devices.TransportNetwork || installs.Load() != 0 {
		t.Fatal("reconciliation rerouted or reinstalled")
	}
}

func TestUnsupportedTransportRejectedBeforeRunner(t *testing.T) {
	var calls atomic.Int32
	m, req, _ := setup(t, func(context.Context, RunRequest, Hooks) (*devices.InstallResult, error) {
		calls.Add(1)
		return nil, nil
	})
	for _, transport := range []devices.Transport{"auto", "wifi", "USB", "usb "} {
		req.Transport = transport
		if _, err := m.Begin(context.Background(), req); err == nil {
			t.Fatal("unsupported transport accepted")
		}
	}
	if calls.Load() != 0 {
		t.Fatal("runner called for invalid transport")
	}
}
