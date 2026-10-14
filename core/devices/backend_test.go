//go:build unix

package devices

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"restore/core/rpc"
)

// Execute this test binary as go-ios. It talks to the actual scoped proxy and
// records only successful install connections, not merely attempted execs.
func TestGoIOSBoundCLIHelper(t *testing.T) {
	if os.Getenv("NAGA_BOUND_CLI_HELPER") != "1" {
		return
	}
	args := os.Args
	for len(args) > 0 && args[0] != "--" {
		args = args[1:]
	}
	if len(args) < 2 {
		os.Exit(2)
	}
	command := args[1]
	network, address, _ := strings.Cut(os.Getenv("USBMUXD_SOCKET_ADDRESS"), "://")
	conn, err := net.Dial(network, address)
	if err != nil {
		os.Exit(3)
	}
	defer conn.Close()
	entries, err := listOnMux(conn)
	if err != nil || len(entries) != 1 {
		os.Exit(4)
	}
	entry := entries[0]
	props := entry["Properties"].(map[string]any)
	id := props["SerialNumber"].(string)
	switch command {
	case "list":
		_ = json.NewEncoder(os.Stdout).Encode([]map[string]any{{"udid": id, "ConnectionType": props["ConnectionType"], "ProductVersion": "27.0"}})
	case "apps":
		_ = json.NewEncoder(os.Stdout).Encode([]map[string]any{{"CFBundleIdentifier": "com.naga.test", "CFBundleShortVersionString": "1.0"}})
	case "install":
		if expected := os.Getenv("NAGA_BOUND_IPA_SHA256"); expected != "" {
			path := ""
			for _, arg := range args[2:] {
				if strings.HasPrefix(arg, "--path=") {
					path = strings.TrimPrefix(arg, "--path=")
				}
			}
			data, err := os.ReadFile(path)
			sum := sha256.Sum256(data)
			if err != nil || hex.EncodeToString(sum[:]) != expected {
				os.Exit(11)
			}
		}
		for _, arg := range args[2:] {
			if strings.HasPrefix(arg, "--udid=") && arg != "--udid="+id {
				os.Exit(5)
			}
		}
		header := make([]byte, 16)
		header[4] = 1
		header[8] = 8
		header[12] = 29
		if err := writeTargetFrame(conn, header, map[string]any{"MessageType": "Connect", "DeviceID": entry["DeviceID"], "PortNumber": uint64(32498)}); err != nil {
			os.Exit(6)
		}
		_, reply, err := readTargetFrame(conn)
		if err != nil || muxNumber(reply["Number"]) != 0 {
			os.Exit(7)
		}
		_, _ = conn.Write([]byte("bound"))
		buf := make([]byte, 5)
		if _, err := io.ReadFull(conn, buf); err != nil || string(buf) != "bound" {
			os.Exit(8)
		}
		if err := os.WriteFile(os.Getenv("NAGA_BOUND_LEDGER"), []byte("installed"), 0o600); err != nil {
			os.Exit(9)
		}
	default:
		os.Exit(10)
	}
}

func boundBackendFixture(t *testing.T) (*GoIOSBackend, string) {
	t.Helper()
	root := t.TempDir()
	file := filepath.Join(root, "test.ipa")
	archive, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(archive)
	w, err := z.Create("Payload/Test.app/Info.plist")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(w, `<plist version="1.0"><dict><key>CFBundleIdentifier</key><string>com.naga.test</string><key>CFBundleShortVersionString</key><string>1.0</string></dict></plist>`)
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	shim := filepath.Join(root, "ios")
	quoted := "'" + strings.ReplaceAll(os.Args[0], "'", "'\\''") + "'"
	body := "#!/bin/sh\nexec " + quoted + " -test.run='^TestGoIOSBoundCLIHelper$' -- \"$@\"\n"
	if err := os.WriteFile(shim, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NAGA_BOUND_CLI_HELPER", "1")
	t.Setenv("NAGA_BOUND_LEDGER", filepath.Join(root, "ledger"))
	return NewGoIOSBackend(&Client{Bin: shim, Queue: rpc.NewSerial(0), IPADir: root}), file
}

func TestGoIOSBackendInstallUsesExplicitRoute(t *testing.T) {
	for _, transport := range []Transport{TransportUSB, TransportNetwork} {
		t.Run(string(transport), func(t *testing.T) {
			fixture := newMuxFixture(t, fixtureEntry(11, "phone-a", "USB"), fixtureEntry(12, "phone-a", "Network"), fixtureEntry(13, "phone-b", "USB"))
			backend, file := boundBackendFixture(t)
			var intent, confirmed atomic.Int32
			result, err := backend.Install(context.Background(), InstallRequest{Target: Target{UDID: "phone-a", Transport: transport}, IPA: file, Bundle: "com.naga.test"},
				&InstallHooks{BeforeCommand: func() error { intent.Add(1); return nil }, CommandConfirmed: func() error { confirmed.Add(1); return nil }})
			if err != nil || result == nil || !result.OK || intent.Load() != 1 || confirmed.Load() != 1 {
				t.Fatalf("install contract: %v", err)
			}
			if _, err := os.Stat(os.Getenv("NAGA_BOUND_LEDGER")); err != nil {
				t.Fatal("CLI did not use bound proxy")
			}
			want := uint64(11)
			if transport == TransportNetwork {
				want = 12
			}
			fixture.mu.Lock()
			defer fixture.mu.Unlock()
			if len(fixture.connected) != 1 || fixture.connected[0] != want {
				t.Fatal("wrong physical route")
			}
		})
	}
}

func TestGoIOSInstallReadsCheckedDescriptorAfterPathReplacement(t *testing.T) {
	newMuxFixture(t, fixtureEntry(11, "phone-a", "USB"))
	backend, path := boundBackendFixture(t)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	t.Setenv("NAGA_BOUND_IPA_SHA256", hex.EncodeToString(sum[:]))
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	result, err := backend.Install(context.Background(), InstallRequest{Target: Target{UDID: "phone-a", Transport: TransportUSB}, IPA: path, File: file}, &InstallHooks{BeforeCommand: func() error {
		if err := os.Rename(path, path+".old"); err != nil {
			return err
		}
		return os.WriteFile(path, []byte("substituted-package"), 0o600)
	}})
	if err != nil || result == nil || !result.OK {
		t.Fatalf("child reopened mutable pathname: %v", err)
	}
}

func TestBoundQueuedOperationRechecksRouteBeforeCommand(t *testing.T) {
	fixture := newMuxFixture(t, fixtureEntry(11, "phone-a", "USB"), fixtureEntry(12, "phone-a", "Network"))
	backend, file := boundBackendFixture(t)
	held, release := make(chan struct{}), make(chan struct{})
	go func() {
		_ = backend.client.Queue.Do(context.Background(), func() error { close(held); <-release; return nil })
	}()
	<-held
	connecting := make(chan struct{})
	done := make(chan error, 1)
	var intent atomic.Int32
	go func() {
		_, err := backend.Install(context.Background(), InstallRequest{Target: Target{UDID: "phone-a", Transport: TransportUSB}, IPA: file},
			&InstallHooks{Stage: func(stage string) error {
				if stage == "connecting" {
					close(connecting)
				}
				return nil
			}, BeforeCommand: func() error { intent.Add(1); return nil }})
		done <- err
	}()
	select {
	case <-connecting:
	case <-time.After(time.Second):
		close(release)
		t.Fatal("scope not bound")
	}
	fixture.set(fixtureEntry(12, "phone-a", "Network"))
	close(release)
	select {
	case err := <-done:
		if codeOf(err) != "DEVICE_TRANSPORT_UNAVAILABLE" {
			t.Fatalf("lost route: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("queue hung")
	}
	if intent.Load() != 0 {
		t.Fatal("effect allowed after route disappeared")
	}
	if _, err := os.Stat(os.Getenv("NAGA_BOUND_LEDGER")); !os.IsNotExist(err) {
		t.Fatal("installation attempted through network fallback")
	}
}

func TestBoundRouteLostAfterIntentDoesNotConnectOtherDevice(t *testing.T) {
	fixture := newMuxFixture(t, fixtureEntry(11, "phone-a", "USB"), fixtureEntry(12, "phone-a", "Network"))
	backend, file := boundBackendFixture(t)
	_, err := backend.Install(context.Background(), InstallRequest{Target: Target{UDID: "phone-a", Transport: TransportUSB}, IPA: file},
		&InstallHooks{BeforeCommand: func() error {
			fixture.set(fixtureEntry(11, "phone-b", "USB"), fixtureEntry(12, "phone-a", "Network"))
			return nil
		}})
	if err == nil {
		t.Fatal("install succeeded after target loss")
	}
	fixture.mu.Lock()
	defer fixture.mu.Unlock()
	if len(fixture.connected) != 0 {
		t.Fatal("Connect reached substituted device")
	}
}

func TestGoIOSBackendCapabilitiesAndWatch(t *testing.T) {
	backend := NewGoIOSBackend(&Client{})
	caps := backend.Capabilities()
	if caps.Backend != "go-ios" || !caps.Install || caps.Watch {
		t.Fatal("backend changed or watch falsely advertised")
	}
	if events, err := backend.Watch(context.Background()); events != nil || err == nil {
		t.Fatal("unsupported watch accepted")
	}
	for _, transport := range []Transport{"auto", "wifi"} {
		if _, err := backend.Info(context.Background(), Target{UDID: "phone-a", Transport: transport}); codeOf(err) != "INVALID_TRANSPORT" {
			t.Fatal(fmt.Sprintf("unexpected transport error: %v", err))
		}
	}
}
