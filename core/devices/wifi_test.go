package devices

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	plist "howett.net/plist"
)

func TestEnableWifiOnCable(t *testing.T) {
	if os.Getenv("NAGA_WIFI_LIVE") == "" {
		t.Skip()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	conn, err := dialMux(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(4 * time.Second))
	if err := muxSend(conn, map[string]any{"MessageType": "ListDevices", "ProgName": "naga", "ClientVersionString": "naga"}); err != nil {
		t.Fatal(err)
	}
	payload, err := muxRecv(conn)
	if err != nil {
		t.Fatal(err)
	}
	var list struct {
		DeviceList []struct {
			Properties struct {
				ConnectionType string `plist:"ConnectionType"`
				SerialNumber   string `plist:"SerialNumber"`
			} `plist:"Properties"`
		} `plist:"DeviceList"`
	}
	if _, err := plist.Unmarshal(payload, &list); err != nil {
		t.Fatal(err)
	}
	var udid string
	for _, d := range list.DeviceList {
		if strings.EqualFold(d.Properties.ConnectionType, "USB") && d.Properties.SerialNumber != "" {
			udid = d.Properties.SerialNumber
			break
		}
	}
	if udid == "" {
		t.Skip()
	}
	if err := enableWifi(ctx, udid); err != nil {
		t.Fatal(err)
	}
	var on bool
	err = withLockdown(ctx, udid, func(rw io.ReadWriter) error {
		v, err := lockdownGetWifi(rw)
		on = v
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if !on {
		t.Fatal("флаг выключен")
	}
}

func TestAllowWifiOnceForUSB(t *testing.T) {
	var calls int
	old := enableWifiFn
	enableWifiFn = func(context.Context, string) error {
		calls++
		return nil
	}
	t.Cleanup(func() { enableWifiFn = old })

	c := &Client{}
	c.allowWifi(context.Background(), []Device{{UDID: "net-1", Network: true}})
	if calls != 0 {
		t.Fatalf("network calls %d", calls)
	}
	c.allowWifi(context.Background(), []Device{{UDID: "usb-1"}})
	c.allowWifi(context.Background(), []Device{{UDID: "usb-1"}})
	if calls != 1 {
		t.Fatalf("usb calls %d", calls)
	}
}

func TestEnableWifiUsesUSBRecord(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	gotPort := 0
	gotID := 0
	gotValue := false
	go serveMux(t, ln, &gotPort, &gotID, &gotValue)

	old := dialMuxFn
	dialMuxFn = func(ctx context.Context) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "tcp", ln.Addr().String())
	}
	t.Cleanup(func() { dialMuxFn = old })

	if err := enableWifi(context.Background(), "phone-1"); err != nil {
		t.Fatal(err)
	}
	if gotID != 7 || gotPort != lockdownPort || !gotValue {
		t.Fatalf("id %d port %d value %v", gotID, gotPort, gotValue)
	}
}

func serveMux(t *testing.T, ln net.Listener, gotPort, gotID *int, gotValue *bool) {
	t.Helper()
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		go handleMux(t, conn, gotPort, gotID, gotValue)
	}
}

func handleMux(t *testing.T, conn net.Conn, gotPort, gotID *int, gotValue *bool) {
	defer conn.Close()
	payload, err := muxRecv(conn)
	if err != nil {
		return
	}
	msg := map[string]any{}
	if _, err := plist.Unmarshal(payload, &msg); err != nil {
		t.Errorf("mux plist: %v", err)
		return
	}
	switch msg["MessageType"] {
	case "ListDevices":
		body, err := plist.Marshal(map[string]any{
			"DeviceList": []map[string]any{
				{"DeviceID": 9, "Properties": map[string]any{"ConnectionType": "Network", "SerialNumber": "phone-1"}},
				{"DeviceID": 7, "Properties": map[string]any{"ConnectionType": "USB", "SerialNumber": "phone-1"}},
			},
		}, plist.XMLFormat)
		if err != nil {
			t.Errorf("list: %v", err)
			return
		}
		writeMux(conn, body)
	case "ReadPairRecord":
		inner, err := plist.Marshal(map[string]any{"HostID": "host-1", "SystemBUID": "buid-1"}, plist.XMLFormat)
		if err != nil {
			t.Errorf("pair inner: %v", err)
			return
		}
		body, err := plist.Marshal(map[string]any{"PairRecordData": inner}, plist.XMLFormat)
		if err != nil {
			t.Errorf("pair: %v", err)
			return
		}
		writeMux(conn, body)
	case "Connect":
		if n, ok := msg["PortNumber"].(uint64); ok {
			*gotPort = int(n)
		}
		if n, ok := msg["DeviceID"].(uint64); ok {
			*gotID = int(n)
		}
		body, err := plist.Marshal(map[string]any{"Number": uint64(0)}, plist.XMLFormat)
		if err != nil {
			t.Errorf("connect: %v", err)
			return
		}
		writeMux(conn, body)
		serveLockdown(t, conn, gotValue)
	default:
		t.Errorf("mux %v", msg["MessageType"])
	}
}

func serveLockdown(t *testing.T, conn net.Conn, gotValue *bool) {
	payload, err := lockdownRecv(conn)
	if err != nil {
		t.Errorf("start: %v", err)
		return
	}
	msg := map[string]any{}
	if _, err := plist.Unmarshal(payload, &msg); err != nil {
		t.Errorf("start plist: %v", err)
		return
	}
	if msg["Request"] != "StartSession" {
		t.Errorf("request %v", msg["Request"])
		return
	}
	body, err := plist.Marshal(map[string]any{"Request": "StartSession", "EnableSessionSSL": false}, plist.XMLFormat)
	if err != nil {
		t.Errorf("session: %v", err)
		return
	}
	writeLockdown(conn, body)
	payload, err = lockdownRecv(conn)
	if err != nil {
		t.Errorf("set: %v", err)
		return
	}
	msg = map[string]any{}
	if _, err := plist.Unmarshal(payload, &msg); err != nil {
		t.Errorf("set plist: %v", err)
		return
	}
	if msg["Key"] != "EnableWifiConnections" || msg["Domain"] != "com.apple.mobile.wireless_lockdown" || msg["Value"] != true {
		t.Errorf("set %#v", msg)
		return
	}
	*gotValue = true
	body, err = plist.Marshal(map[string]any{"Request": "SetValue"}, plist.XMLFormat)
	if err != nil {
		t.Errorf("ack: %v", err)
		return
	}
	writeLockdown(conn, body)
}

func writeMux(w io.Writer, body []byte) {
	header := make([]byte, 16)
	binary.LittleEndian.PutUint32(header[0:4], uint32(16+len(body)))
	binary.LittleEndian.PutUint32(header[4:8], 1)
	binary.LittleEndian.PutUint32(header[8:12], 8)
	binary.LittleEndian.PutUint32(header[12:16], 1)
	_, _ = w.Write(header)
	_, _ = w.Write(body)
}

func writeLockdown(w io.Writer, body []byte) {
	var lenb [4]byte
	binary.BigEndian.PutUint32(lenb[:], uint32(len(body)))
	_, _ = w.Write(lenb[:])
	_, _ = w.Write(body)
}
