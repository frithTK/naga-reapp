//go:build unix

package devices

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

type muxFixture struct {
	mu        sync.Mutex
	ln        net.Listener
	entries   []map[string]any
	calls     []string
	connected []uint64
	clients   map[net.Conn]struct{}
	closed    bool
	wg        sync.WaitGroup
}

func fixtureEntry(id uint64, udid, transport string) map[string]any {
	return map[string]any{"DeviceID": id, "Properties": map[string]any{
		"DeviceID": id, "SerialNumber": udid, "ConnectionType": transport}}
}

func newMuxFixture(t *testing.T, entries ...map[string]any) *muxFixture {
	t.Helper()
	path := filepath.Join(t.TempDir(), "mux.sock")
	t.Setenv("USBMUXD_SOCKET_ADDRESS", "")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	m := &muxFixture{ln: ln, entries: entries, clients: map[net.Conn]struct{}{}}
	old := realMuxPath
	realMuxPath = path
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			m.mu.Lock()
			if m.closed {
				m.mu.Unlock()
				_ = conn.Close()
				continue
			}
			m.clients[conn] = struct{}{}
			m.mu.Unlock()
			m.wg.Add(1)
			go m.serve(conn)
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		m.mu.Lock()
		m.closed = true
		for c := range m.clients {
			_ = c.Close()
		}
		m.mu.Unlock()
		m.wg.Wait()
		realMuxPath = old
	})
	return m
}

func (m *muxFixture) serve(conn net.Conn) {
	defer m.wg.Done()
	defer func() { _ = conn.Close(); m.mu.Lock(); delete(m.clients, conn); m.mu.Unlock() }()
	for {
		raw, msg, err := readTargetFrame(conn)
		if err != nil {
			return
		}
		kind, _ := msg["MessageType"].(string)
		m.mu.Lock()
		m.calls = append(m.calls, kind)
		entries := append([]map[string]any(nil), m.entries...)
		m.mu.Unlock()
		switch kind {
		case "ListDevices":
			list := make([]any, len(entries))
			for i := range entries {
				list[i] = entries[i]
			}
			if writeTargetFrame(conn, raw, map[string]any{"DeviceList": list}) != nil {
				return
			}
		case "Connect":
			m.mu.Lock()
			m.connected = append(m.connected, muxNumber(msg["DeviceID"]))
			m.mu.Unlock()
			if writeTargetFrame(conn, raw, map[string]any{"Number": uint64(0)}) != nil {
				return
			}
			_, _ = io.Copy(conn, conn)
			return
		case "ReadBUID":
			if writeTargetFrame(conn, raw, map[string]any{"BUID": "test-host"}) != nil {
				return
			}
		case "ReadPairRecord":
			if writeTargetFrame(conn, raw, map[string]any{"PairRecordData": []byte("synthetic-pair")}) != nil {
				return
			}
		default:
			if writeTargetFrame(conn, raw, map[string]any{"Number": uint64(1)}) != nil {
				return
			}
		}
	}
}

func (m *muxFixture) set(entries ...map[string]any) { m.mu.Lock(); m.entries = entries; m.mu.Unlock() }

func scopeFor(t *testing.T, transport Transport) *targetMux {
	t.Helper()
	scope, err := openTargetMux(context.Background(), Target{UDID: "phone-a", Transport: transport})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(scope.close)
	return scope
}

func muxCall(t *testing.T, conn net.Conn, tag uint32, msg map[string]any) map[string]any {
	t.Helper()
	header := make([]byte, 16)
	binary.LittleEndian.PutUint32(header[4:], 1)
	binary.LittleEndian.PutUint32(header[8:], 8)
	binary.LittleEndian.PutUint32(header[12:], tag)
	_ = conn.SetDeadline(time.Now().Add(time.Second))
	if err := writeTargetFrame(conn, header, msg); err != nil {
		t.Fatal(err)
	}
	raw, reply, err := readTargetFrame(conn)
	if err != nil {
		t.Fatal(err)
	}
	if binary.LittleEndian.Uint32(raw[12:]) != tag {
		t.Fatal("response tag changed")
	}
	return reply
}

func dialScope(t *testing.T, scope *targetMux) net.Conn {
	t.Helper()
	conn, err := net.Dial("unix", scope.uri[len("unix://"):])
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func TestTargetMuxFiltersDeviceAndTransport(t *testing.T) {
	newMuxFixture(t, fixtureEntry(11, "phone-a", "USB"), fixtureEntry(12, "phone-a", "Network"), fixtureEntry(13, "phone-b", "USB"))
	for _, transport := range []Transport{TransportUSB, TransportNetwork} {
		t.Run(string(transport), func(t *testing.T) {
			scope := scopeFor(t, transport)
			conn := dialScope(t, scope)
			reply := muxCall(t, conn, 19, map[string]any{"MessageType": "ListDevices"})
			list := reply["DeviceList"].([]any)
			if len(list) != 1 {
				t.Fatal("unselected devices exposed")
			}
			entry := list[0].(map[string]any)
			if !matchesMuxEntry(entry, scope.target) {
				t.Fatal("wrong transport exposed")
			}
			sock, err := os.Stat(scope.uri[len("unix://"):])
			if err != nil || sock.Mode().Perm() != 0o600 {
				t.Fatal("socket permissions")
			}
			dir, err := os.Stat(filepath.Dir(scope.uri[len("unix://"):]))
			if err != nil || dir.Mode().Perm() != 0o700 {
				t.Fatal("private directory permissions")
			}
		})
	}
}

func TestTargetMuxDisconnectNeverUsesOtherTransportOrReusedID(t *testing.T) {
	fixture := newMuxFixture(t, fixtureEntry(11, "phone-a", "USB"), fixtureEntry(12, "phone-a", "Network"))
	scope := scopeFor(t, TransportUSB)
	fixture.set(fixtureEntry(11, "phone-b", "USB"), fixtureEntry(12, "phone-a", "Network"))
	conn := dialScope(t, scope)
	reply := muxCall(t, conn, 20, map[string]any{"MessageType": "ListDevices"})
	if len(reply["DeviceList"].([]any)) != 0 {
		t.Fatal("route was substituted")
	}
	reply = muxCall(t, conn, 21, map[string]any{"MessageType": "Connect", "DeviceID": uint64(11), "PortNumber": uint64(32498)})
	if muxNumber(reply["Number"]) == 0 {
		t.Fatal("reused DeviceID accepted")
	}
	fixture.mu.Lock()
	defer fixture.mu.Unlock()
	if len(fixture.connected) != 0 {
		t.Fatal("Connect reached another device")
	}
}

func TestTargetMuxConnectChecksOnSameUpstreamAndCopiesData(t *testing.T) {
	fixture := newMuxFixture(t, fixtureEntry(11, "phone-a", "USB"), fixtureEntry(12, "phone-a", "Network"))
	scope := scopeFor(t, TransportUSB)
	conn := dialScope(t, scope)
	reply := muxCall(t, conn, 22, map[string]any{"MessageType": "Connect", "DeviceID": uint64(11), "PortNumber": uint64(32498)})
	if muxNumber(reply["Number"]) != 0 {
		t.Fatal("Connect failed")
	}
	if _, err := conn.Write([]byte("payload")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 7)
	if _, err := io.ReadFull(conn, buf); err != nil || string(buf) != "payload" {
		t.Fatal("data stream changed")
	}
	fixture.mu.Lock()
	defer fixture.mu.Unlock()
	if len(fixture.connected) != 1 || fixture.connected[0] != 11 {
		t.Fatal("wrong route used")
	}
}

func TestTargetMuxRejectsForeignPairRecordsAndUnfilteredListen(t *testing.T) {
	fixture := newMuxFixture(t, fixtureEntry(11, "phone-a", "USB"))
	scope := scopeFor(t, TransportUSB)
	conn := dialScope(t, scope)
	if muxCall(t, conn, 23, map[string]any{"MessageType": "ReadBUID"})["BUID"] != "test-host" {
		t.Fatal("ReadBUID failed")
	}
	if muxCall(t, conn, 24, map[string]any{"MessageType": "ReadPairRecord", "PairRecordID": "phone-a"})["PairRecordData"] == nil {
		t.Fatal("pair unavailable")
	}
	reply := muxCall(t, conn, 25, map[string]any{"MessageType": "Listen"})
	if muxNumber(reply["Number"]) == 0 {
		t.Fatal("Listen accepted")
	}
	conn = dialScope(t, scope)
	header := make([]byte, 16)
	binary.LittleEndian.PutUint32(header[4:], 1)
	binary.LittleEndian.PutUint32(header[8:], 8)
	if err := writeTargetFrame(conn, header, map[string]any{"MessageType": "ReadPairRecord", "PairRecordID": "phone-b"}); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(time.Second))
	if _, _, err := readTargetFrame(conn); err == nil {
		t.Fatal("foreign pair record returned")
	}
	fixture.mu.Lock()
	defer fixture.mu.Unlock()
	for _, kind := range fixture.calls {
		if kind == "Listen" {
			t.Fatal("Listen forwarded")
		}
	}
}

func TestTargetMuxCancelClosesIdleAndConnectedClients(t *testing.T) {
	newMuxFixture(t, fixtureEntry(11, "phone-a", "USB"))
	ctx, cancel := context.WithCancel(context.Background())
	scope, err := openTargetMux(ctx, Target{UDID: "phone-a", Transport: TransportUSB})
	if err != nil {
		t.Fatal(err)
	}
	defer scope.close()
	connected := dialScope(t, scope)
	muxCall(t, connected, 26, map[string]any{"MessageType": "Connect", "DeviceID": uint64(11), "PortNumber": uint64(32498)})
	idle := dialScope(t, scope)
	_, _ = idle.Write([]byte{1, 2}) // Incomplete envelope must not hold Close forever.
	cancel()
	closed := make(chan struct{})
	go func() { scope.close(); close(closed) }()
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("Close blocked")
	}
	if _, err := os.Stat(scope.uri[len("unix://"):]); !os.IsNotExist(err) {
		t.Fatal("socket not removed")
	}
	_ = connected.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := connected.Read(make([]byte, 1)); err == nil {
		t.Fatal("connected stream survived cancel")
	}
}

func TestTargetMuxRejectsMissingUSBWithoutNetworkDiscovery(t *testing.T) {
	newMuxFixture(t, fixtureEntry(12, "phone-a", "Network"))
	_, err := openTargetMux(context.Background(), Target{UDID: "phone-a", Transport: TransportUSB})
	if codeOf(err) != "DEVICE_TRANSPORT_UNAVAILABLE" {
		t.Fatal("missing USB silently changed route")
	}
}

func TestTargetNetworkDiscoveryChecksIdentityAndPinsAddress(t *testing.T) {
	newMuxFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var mu sync.Mutex
	identity := "phone-a"
	ln, err := net.Listen("tcp", "127.0.0.2:62078")
	if err != nil {
		t.Fatal("fixture could not bind isolated lockdown port")
	}
	defer ln.Close()
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(time.Second))
				_, err := lockdownRecv(conn)
				if err != nil {
					return
				}
				mu.Lock()
				value := identity
				mu.Unlock()
				_ = lockdownSend(conn, map[string]any{"Value": value})
			}()
		}
	}()
	t.Cleanup(func() { cancel(); _ = ln.Close(); wg.Wait() })
	dir := t.TempDir()
	stub := filepath.Join(dir, "avahi-browse")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\nprintf '%s\\n' '=;eth0;IPv4;fixture;_apple-mobdev2._tcp;local;host;127.0.0.2;62078;'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	scope, err := openTargetMux(ctx, Target{UDID: "phone-a", Transport: TransportNetwork})
	if err != nil {
		t.Fatal(err)
	}
	defer scope.close()
	if scope.route.ip != "127.0.0.2" {
		t.Fatal("discovery selected wrong address")
	}
	if err := scope.check(ctx); err != nil {
		t.Fatal("selected network phone unavailable")
	}
	echo, err := net.Listen("tcp", "127.0.0.2:0")
	if err != nil {
		t.Fatal(err)
	}
	defer echo.Close()
	go func() {
		conn, err := echo.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = io.Copy(conn, conn)
	}()
	conn := dialScope(t, scope)
	port := echo.Addr().(*net.TCPAddr).Port
	reply := muxCall(t, conn, 31, map[string]any{"MessageType": "Connect", "DeviceID": uint64(targetMuxID), "PortNumber": uint64(swapPort(port))})
	if muxNumber(reply["Number"]) != 0 {
		t.Fatal("selected network connection failed")
	}
	_, _ = conn.Write([]byte("network"))
	data := make([]byte, 7)
	if _, err := io.ReadFull(conn, data); err != nil || string(data) != "network" {
		t.Fatal("network data stream changed")
	}
	mu.Lock()
	identity = "phone-b"
	mu.Unlock()
	if codeOf(scope.check(ctx)) != "DEVICE_TRANSPORT_UNAVAILABLE" {
		t.Fatal("IP reused by another device was accepted")
	}
	conn = dialScope(t, scope)
	reply = muxCall(t, conn, 30, map[string]any{"MessageType": "ListDevices"})
	if len(reply["DeviceList"].([]any)) != 0 {
		t.Fatal("network route switched devices")
	}
	if _, err := openTargetMux(ctx, Target{UDID: "phone-a", Transport: TransportNetwork}); codeOf(err) != "DEVICE_TRANSPORT_UNAVAILABLE" {
		t.Fatal("discovery accepted wrong identity")
	}
}
