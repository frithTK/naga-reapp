//go:build unix

package devices

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	plist "howett.net/plist"
)

func TestTunnelClass(t *testing.T) {
	if tunnelClass([]byte(`[]`)) != "no address" {
		t.Fatal("empty")
	}
	if tunnelClass([]byte(`[{"address":"","rsdPort":9}]`)) != "no address" {
		t.Fatal("blank address")
	}
	if tunnelClass([]byte(`[{"address":"fd00::1","rsdPort":0}]`)) != "no address" {
		t.Fatal("zero port")
	}
	if tunnelClass([]byte(`[{"address":"fd00::1","rsdPort":9}]`)) != "туннель отдал адрес" {
		t.Fatal("ok")
	}
}

func TestUserspaceTunnelProbe(t *testing.T) {
	if os.Getenv("NAGA_TUNNEL_PROBE") == "" {
		t.Skip()
	}
	class, hold := probeUserspaceTunnel()
	writeTunnelResearch(class)
	if hold != nil {
		<-hold
	}
}

func tunnelClass(body []byte) string {
	var rows []struct {
		Address string `json:"address"`
		RsdPort int    `json:"rsdPort"`
	}
	if json.Unmarshal(body, &rows) != nil {
		return "no address"
	}
	for _, row := range rows {
		if row.Address != "" && row.RsdPort != 0 {
			return "туннель отдал адрес"
		}
	}
	return "no address"
}

func writeTunnelResearch(class string) {
	path := filepath.Join("..", "..", "research", "wifi-tunnel.md")
	_ = os.WriteFile(path, []byte(class+"\n"), 0o644)
}

func probeUserspaceTunnel() (string, <-chan struct{}) {
	iosBin, err := filepath.Abs(filepath.Join("..", "..", "tools", "bin", "ios"))
	if err != nil {
		return "exit", nil
	}
	if _, err := os.Stat(iosBin); err != nil {
		return "exit", nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, err := net.DialTimeout("unix", realMuxPath, time.Second); err != nil {
		_ = startUsbmuxd(ctx)
	}
	phone := currentPhone(context.Background())
	if phone.udid == "" {
		return "skip", nil
	}
	if serialOnRealUSB(phone.udid) {
		return "skip", nil
	}
	sock, err := startUSBBridge()
	if err != nil {
		return "exit", nil
	}
	pairDir := filepath.Join(os.TempDir(), "naga-tunnel-pairs")
	if err := os.MkdirAll(pairDir, 0o700); err != nil {
		return "exit", nil
	}
	logPath := filepath.Join(os.TempDir(), "naga-tunnel-ios.log")
	logf, err := os.Create(logPath)
	if err != nil {
		return "exit", nil
	}
	client := &http.Client{Timeout: time.Second}
	shut := &http.Client{Timeout: 200 * time.Millisecond}
	_, _ = shut.Get("http://127.0.0.1:28100/shutdown")

	cmd := exec.Command(iosBin, "tunnel", "start", "--userspace", "--tunnel-info-port=28100", "--pair-record-path="+pairDir)
	cmd.Env = envWithMux(sock)
	cmd.Dir = pairDir
	cmd.Stdout = logf
	cmd.Stderr = logf
	if err := cmd.Start(); err != nil {
		logf.Close()
		return "exit", nil
	}
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
		logf.Close()
	}()

	ready := false
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-exited:
			return "exit", nil
		default:
		}
		resp, err := client.Get("http://127.0.0.1:28100/ready")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				ready = true
				break
			}
		}
		time.Sleep(300 * time.Millisecond)
	}
	if !ready {
		_, _ = client.Get("http://127.0.0.1:28100/shutdown")
		select {
		case <-exited:
		case <-time.After(2 * time.Second):
			_ = cmd.Process.Kill()
		}
		return "timeout", nil
	}
	resp, err := client.Get("http://127.0.0.1:28100/tunnels")
	if err != nil {
		_, _ = client.Get("http://127.0.0.1:28100/shutdown")
		return "no address", nil
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	class := tunnelClass(body)
	if class != "туннель отдал адрес" {
		_, _ = client.Get("http://127.0.0.1:28100/shutdown")
		select {
		case <-exited:
		case <-time.After(2 * time.Second):
			_ = cmd.Process.Kill()
		}
		return class, nil
	}
	return class, exited
}

func envWithMux(sock string) []string {
	line := "USBMUXD_SOCKET_ADDRESS=unix://" + sock
	var out []string
	replaced := false
	for _, item := range os.Environ() {
		if strings.HasPrefix(item, "GO_IOS_UDID=") {
			continue
		}
		if strings.HasPrefix(item, "USBMUXD_SOCKET_ADDRESS=") {
			out = append(out, line)
			replaced = true
			continue
		}
		out = append(out, item)
	}
	if !replaced {
		out = append(out, line)
	}
	return out
}

func serialOnRealUSB(udid string) bool {
	conn, err := net.DialTimeout("unix", realMuxPath, time.Second)
	if err != nil {
		return false
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	if err := muxSend(conn, map[string]any{"MessageType": "ListDevices"}); err != nil {
		return false
	}
	_, payload, err := readMuxFrame(conn)
	if err != nil {
		return false
	}
	msg := map[string]any{}
	if _, err := plist.Unmarshal(payload, &msg); err != nil {
		return false
	}
	list, _ := msg["DeviceList"].([]any)
	for _, item := range list {
		entry, ok := item.(map[string]any)
		if !ok {
			continue
		}
		props, _ := entry["Properties"].(map[string]any)
		sn, _ := props["SerialNumber"].(string)
		kind, _ := props["ConnectionType"].(string)
		if strings.EqualFold(sn, udid) && strings.EqualFold(kind, "USB") {
			return true
		}
	}
	return false
}
