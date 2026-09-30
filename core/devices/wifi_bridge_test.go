//go:build unix

package devices

import (
	"context"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	plist "howett.net/plist"
	"restore/core/rpc"
)

func TestWifiListLive(t *testing.T) {
	if os.Getenv("NAGA_WIFI_LIVE") == "" {
		t.Skip()
	}
	c := &Client{
		Bin:   "/home/frith/projects/restore/tools/bin/ios",
		Queue: rpc.NewSerial(0),
		Log:   slog.Default(),
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	devs, err := c.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	net := 0
	for _, d := range devs {
		if d.Network {
			net++
		}
	}
	if net == 0 {
		t.Fatalf("network phones 0, total %d", len(devs))
	}
	var udid string
	for _, d := range devs {
		if d.Network {
			udid = d.UDID
		}
	}
	if udid == "" {
		t.Fatal("no network phone")
	}
}

func TestUnswapPort(t *testing.T) {
	if unswapPort(lockdownPort) != 62078 {
		t.Fatalf("port %d", unswapPort(lockdownPort))
	}
}

func TestBridgeListsNetworkPhone(t *testing.T) {
	up := filepath.Join(t.TempDir(), "mux.sock")
	uln, err := net.Listen("unix", up)
	if err != nil {
		t.Fatal(err)
	}
	defer uln.Close()
	go func() {
		for {
			conn, err := uln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				_, _, err := readMuxFrame(conn)
				if err != nil {
					return
				}
				body, _ := plist.Marshal(map[string]any{"DeviceList": []any{}}, plist.XMLFormat)
				_ = writeMuxBytes(conn, body)
			}()
		}
	}()

	phoneLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer phoneLn.Close()
	got := make(chan string, 1)
	go func() {
		conn, err := phoneLn.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		buf := make([]byte, 4)
		_, _ = conn.Read(buf)
		got <- string(buf)
	}()

	oldPath := realMuxPath
	realMuxPath = up
	t.Cleanup(func() { realMuxPath = oldPath })
	phoneMu.Lock()
	phone = netPhone{ip: "127.0.0.1", udid: "phone-1"}
	phoneAt = time.Now()
	phoneMu.Unlock()
	t.Cleanup(func() {
		phoneMu.Lock()
		phone = netPhone{}
		phoneMu.Unlock()
	})

	path, err := startBridge()
	if err != nil {
		t.Fatal(err)
	}
	client, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if err := muxSend(client, map[string]any{"MessageType": "ListDevices"}); err != nil {
		t.Fatal(err)
	}
	_, payload, err := readMuxFrame(client)
	if err != nil {
		t.Fatal(err)
	}
	msg := map[string]any{}
	if _, err := plist.Unmarshal(payload, &msg); err != nil {
		t.Fatal(err)
	}
	list, _ := msg["DeviceList"].([]any)
	if len(list) != 1 {
		t.Fatalf("list %d", len(list))
	}

	host, port, err := net.SplitHostPort(phoneLn.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	_ = host
	phoneMu.Lock()
	phone.ip = "127.0.0.1"
	phoneMu.Unlock()
	// Dial the listener port by pretending the swapped port unswaps to it.
	// The production path unswaps to 62078. Here connect directly.
	swapped := swapPort(mustPort(t, port))
	if err := muxSend(client, map[string]any{"MessageType": "Connect", "DeviceID": netDeviceID, "PortNumber": swapped}); err != nil {
		t.Fatal(err)
	}
	_, resp, err := readMuxFrame(client)
	if err != nil {
		t.Fatal(err)
	}
	ack := map[string]any{}
	if _, err := plist.Unmarshal(resp, &ack); err != nil {
		t.Fatal(err)
	}
	if deviceID(ack["Number"]) != 0 {
		t.Fatalf("connect %#v", ack)
	}
	if _, err := client.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	select {
	case s := <-got:
		if s != "ping" {
			t.Fatalf("phone got %q", s)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("phone got nothing")
	}
}

func mustPort(t *testing.T, s string) int {
	t.Helper()
	var n int
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return n
}

func swapPort(port int) int {
	return unswapPort(port)
}

func TestUSBBridgeLabelsUSB(t *testing.T) {
	up := filepath.Join(t.TempDir(), "mux.sock")
	uln, err := net.Listen("unix", up)
	if err != nil {
		t.Fatal(err)
	}
	defer uln.Close()
	go func() {
		for {
			conn, err := uln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				_, _, err := readMuxFrame(conn)
				if err != nil {
					return
				}
				body, _ := plist.Marshal(map[string]any{"DeviceList": []any{}}, plist.XMLFormat)
				_ = writeMuxBytes(conn, body)
			}()
		}
	}()
	oldPath := realMuxPath
	realMuxPath = up
	t.Cleanup(func() { realMuxPath = oldPath })
	phoneMu.Lock()
	phone = netPhone{ip: "127.0.0.1", udid: "phone-1"}
	phoneAt = time.Now()
	phoneMu.Unlock()
	t.Cleanup(func() {
		phoneMu.Lock()
		phone = netPhone{}
		phoneMu.Unlock()
	})

	usbPath, err := startUSBBridge()
	if err != nil {
		t.Fatal(err)
	}
	if got := listedConnType(t, usbPath); got != "USB" {
		t.Fatalf("usb bridge %q", got)
	}
	netPath, err := startBridge()
	if err != nil {
		t.Fatal(err)
	}
	if got := listedConnType(t, netPath); got != "Network" {
		t.Fatalf("window bridge %q", got)
	}
}

func listedConnType(t *testing.T, path string) string {
	t.Helper()
	client, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if err := muxSend(client, map[string]any{"MessageType": "ListDevices"}); err != nil {
		t.Fatal(err)
	}
	_, payload, err := readMuxFrame(client)
	if err != nil {
		t.Fatal(err)
	}
	msg := map[string]any{}
	if _, err := plist.Unmarshal(payload, &msg); err != nil {
		t.Fatal(err)
	}
	list, _ := msg["DeviceList"].([]any)
	if len(list) != 1 {
		t.Fatalf("list %d", len(list))
	}
	entry, _ := list[0].(map[string]any)
	props, _ := entry["Properties"].(map[string]any)
	kind, _ := props["ConnectionType"].(string)
	return kind
}

func TestBrowseSkipsNonIPv4(t *testing.T) {
	if lockdownOpen(context.Background(), "127.0.0.1") {
		t.Fatal("unexpected open lockdown")
	}
}
