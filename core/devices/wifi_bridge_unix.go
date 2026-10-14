//go:build unix

package devices

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	plist "howett.net/plist"
)

const netDeviceID = 20001

var realMuxPath = "/var/run/usbmuxd"

type netPhone struct {
	ip   string
	udid string
}

var (
	phoneMu sync.Mutex
	phone   netPhone
	phoneAt time.Time
)

func (c *Client) ensureBridge() {
	c.bridgeOnce.Do(func() {
		path, err := startBridge()
		if err != nil {
			if c.Log != nil {
				c.Log.Debug("мост к телефону по сети не запустился", "err", err)
			}
			return
		}
		c.bridgeSock = path
	})
}

func (c *Client) iosEnv() []string {
	if c.commandEnv != nil {
		return c.commandEnv
	}
	c.ensureBridge()
	if c.bridgeSock == "" {
		return nil
	}
	env := os.Environ()
	line := "USBMUXD_SOCKET_ADDRESS=unix://" + c.bridgeSock
	replaced := false
	for i, item := range env {
		if strings.HasPrefix(item, "USBMUXD_SOCKET_ADDRESS=") {
			env[i] = line
			replaced = true
		}
	}
	if !replaced {
		env = append(env, line)
	}
	return env
}

func startBridge() (string, error) {
	return listenBridge(filepath.Join(os.TempDir(), fmt.Sprintf("naga-usbmux-%d.sock", os.Getuid())), "Network")
}

// Historical userspace-tunnel experiment: this relabels a network phone as USB.
// Installation must use openTargetMux, which enforces the actual transport.
func startUSBBridge() (string, error) {
	return listenBridge(filepath.Join(os.TempDir(), fmt.Sprintf("naga-usbmux-usb-%d.sock", os.Getuid())), "USB")
}

func listenBridge(path, connType string) (string, error) {
	_ = os.Remove(path)
	ln, err := net.Listen("unix", path)
	if err != nil {
		return "", err
	}
	_ = os.Chmod(path, 0o600)
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go serveBridge(conn, connType)
		}
	}()
	return path, nil
}

func serveBridge(client net.Conn, connType string) {
	defer client.Close()
	for {
		raw, payload, err := readMuxFrame(client)
		if err != nil {
			return
		}
		msg := map[string]any{}
		if _, err := plist.Unmarshal(payload, &msg); err != nil {
			return
		}
		switch msg["MessageType"] {
		case "Connect":
			if deviceID(msg["DeviceID"]) == netDeviceID {
				if err := connectNetPhone(client, portOf(msg["PortNumber"])); err != nil {
					return
				}
				return
			}
			if err := spliceReal(client, raw); err != nil {
				return
			}
			return
		case "Listen":
			if err := spliceReal(client, raw); err != nil {
				return
			}
			return
		default:
			resp, err := proxyMux(raw)
			if err != nil {
				return
			}
			if msg["MessageType"] == "ListDevices" {
				resp = mergeNetPhone(resp, connType)
			}
			if err := writeMuxBytes(client, resp); err != nil {
				return
			}
		}
	}
}

func connectNetPhone(client net.Conn, swapped int) error {
	p := currentPhone(context.Background())
	port := unswapPort(swapped)
	if p.ip == "" {
		return writeMuxResult(client, 2)
	}
	phoneConn, err := net.DialTimeout("tcp", net.JoinHostPort(p.ip, fmt.Sprintf("%d", port)), 5*time.Second)
	if err != nil {
		return writeMuxResult(client, 3)
	}
	if err := writeMuxResult(client, 0); err != nil {
		phoneConn.Close()
		return err
	}
	splice(client, phoneConn)
	return nil
}

func writeMuxResult(w io.Writer, code int) error {
	body, err := plist.Marshal(map[string]any{"Number": uint64(code)}, plist.XMLFormat)
	if err != nil {
		return err
	}
	return writeMuxBytes(w, body)
}

func proxyMux(raw []byte) ([]byte, error) {
	up, err := dialRealMux()
	if err != nil {
		return nil, err
	}
	defer up.Close()
	_ = up.SetDeadline(time.Now().Add(4 * time.Second))
	if _, err := up.Write(raw); err != nil {
		return nil, err
	}
	_, payload, err := readMuxFrame(up)
	return payload, err
}

func mergeNetPhone(payload []byte, connType string) []byte {
	p := currentPhone(context.Background())
	if p.udid == "" {
		return payload
	}
	msg := map[string]any{}
	if _, err := plist.Unmarshal(payload, &msg); err != nil {
		return payload
	}
	list, _ := msg["DeviceList"].([]any)
	for _, item := range list {
		entry, ok := item.(map[string]any)
		if !ok {
			continue
		}
		props, _ := entry["Properties"].(map[string]any)
		sn, _ := props["SerialNumber"].(string)
		if strings.EqualFold(sn, p.udid) {
			return payload
		}
	}
	list = append(list, map[string]any{
		"DeviceID": netDeviceID,
		"Properties": map[string]any{
			"ConnectionType": connType,
			"SerialNumber":   p.udid,
			"DeviceID":       netDeviceID,
		},
	})
	msg["DeviceList"] = list
	body, err := plist.Marshal(msg, plist.XMLFormat)
	if err != nil {
		return payload
	}
	return body
}

func currentPhone(ctx context.Context) netPhone {
	phoneMu.Lock()
	fresh := phone.ip != "" && time.Since(phoneAt) < 10*time.Second
	cached := phone
	phoneMu.Unlock()
	if fresh {
		return cached
	}
	found := discoverPhone(ctx)
	phoneMu.Lock()
	phone = found
	phoneAt = time.Now()
	phoneMu.Unlock()
	return found
}

func discoverPhone(ctx context.Context) netPhone {
	ip := browseMobdev(ctx)
	if ip == "" {
		return netPhone{}
	}
	udid := pairedUDID(ctx, ip)
	if udid == "" {
		return netPhone{}
	}
	return netPhone{ip: ip, udid: udid}
}

func browseMobdev(ctx context.Context) string {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "avahi-browse", "-rpt", "-t", "_apple-mobdev2._tcp").Output()
	if err != nil && len(out) == 0 {
		return ""
	}
	for _, line := range strings.Split(string(out), "\n") {
		if !strings.HasPrefix(line, "=;") {
			continue
		}
		parts := strings.Split(line, ";")
		if len(parts) < 9 || parts[2] != "IPv4" {
			continue
		}
		ip := parts[7]
		if strings.Count(ip, ".") != 3 {
			continue
		}
		if lockdownOpen(ctx, ip) {
			return ip
		}
	}
	return ""
}

func lockdownOpen(ctx context.Context, ip string) bool {
	d := net.Dialer{Timeout: 2 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(ip, "62078"))
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

func pairedUDID(ctx context.Context, ip string) string {
	entries, err := os.ReadDir("/var/lib/lockdown")
	if err != nil {
		return ""
	}
	for _, entry := range entries {
		name := strings.TrimSuffix(entry.Name(), ".plist")
		if name == entry.Name() || len(name) < 20 || !strings.Contains(name, "-") {
			continue
		}
		if pairWorks(ctx, ip, name) {
			return name
		}
	}
	return ""
}

func pairWorks(ctx context.Context, ip, udid string) bool {
	rec, err := readPair(ctx, udid)
	if err != nil {
		return false
	}
	d := net.Dialer{Timeout: 3 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(ip, "62078"))
	if err != nil {
		return false
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(4 * time.Second))
	_, err = lockdownStart(conn, rec)
	return err == nil
}

func spliceReal(client net.Conn, raw []byte) error {
	up, err := dialRealMux()
	if err != nil {
		return err
	}
	if _, err := up.Write(raw); err != nil {
		up.Close()
		return err
	}
	splice(client, up)
	return nil
}

func dialRealMux() (net.Conn, error) {
	return net.DialTimeout("unix", realMuxPath, 3*time.Second)
}

func deviceID(v any) int {
	switch n := v.(type) {
	case uint64:
		return int(n)
	case int64:
		return int(n)
	case int:
		return n
	case float64:
		return int(n)
	default:
		return 0
	}
}

func portOf(v any) int {
	return deviceID(v)
}

func unswapPort(swapped int) int {
	p := uint16(swapped)
	return int(p<<8 | p>>8)
}

func readMuxFrame(r io.Reader) (raw []byte, payload []byte, err error) {
	header := make([]byte, 16)
	if _, err = io.ReadFull(r, header); err != nil {
		return nil, nil, err
	}
	n := binary.LittleEndian.Uint32(header[0:4])
	if n < 16 || n > 1<<20 {
		return nil, nil, fmt.Errorf("usbmux length %d", n)
	}
	payload = make([]byte, n-16)
	if _, err = io.ReadFull(r, payload); err != nil {
		return nil, nil, err
	}
	return append(header, payload...), payload, nil
}

func writeMuxBytes(w io.Writer, body []byte) error {
	header := make([]byte, 16)
	binary.LittleEndian.PutUint32(header[0:4], uint32(16+len(body)))
	binary.LittleEndian.PutUint32(header[4:8], 1)
	binary.LittleEndian.PutUint32(header[8:12], 8)
	binary.LittleEndian.PutUint32(header[12:16], 1)
	if _, err := w.Write(header); err != nil {
		return err
	}
	_, err := w.Write(body)
	return err
}

func splice(a, b net.Conn) {
	_ = a.SetDeadline(time.Time{})
	_ = b.SetDeadline(time.Time{})
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		_, _ = io.Copy(b, a)
		_ = b.Close()
		wg.Done()
	}()
	go func() {
		_, _ = io.Copy(a, b)
		_ = a.Close()
		wg.Done()
	}()
	wg.Wait()
}
