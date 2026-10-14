//go:build unix

package devices

import (
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	plist "howett.net/plist"
)

func targetMuxUpstream() (string, string) {
	if os.Getenv("USBMUXD_SOCKET_ADDRESS") != "" {
		return muxNetAddr()
	}
	return "unix", realMuxPath
}

func listenTargetMux() (net.Listener, string, func(), error) {
	dir, err := os.MkdirTemp("", "naga-mux-")
	if err != nil {
		return nil, "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	path := filepath.Join(dir, "mux.sock")
	ln, err := net.Listen("unix", path)
	if err == nil {
		err = os.Chmod(path, 0o600)
	}
	if err != nil {
		if ln != nil {
			_ = ln.Close()
		}
		cleanup()
		return nil, "", nil, err
	}
	return ln, "unix://" + path, cleanup, nil
}

func findTargetNetwork(ctx context.Context, udid string) string {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, _ := exec.CommandContext(ctx, "avahi-browse", "-rpt", "-t", "_apple-mobdev2._tcp").Output()
	for _, line := range strings.Split(string(out), "\n") {
		parts := strings.Split(line, ";")
		if len(parts) < 9 || parts[0] != "=" || parts[2] != "IPv4" || net.ParseIP(parts[7]) == nil {
			continue
		}
		if targetNetworkMatches(ctx, parts[7], udid) {
			return parts[7]
		}
	}
	return ""
}

func targetNetworkMatches(ctx context.Context, ip, udid string) bool {
	conn, err := dialTargetMux(ctx, "tcp", net.JoinHostPort(ip, "62078"))
	if err != nil {
		return false
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	if lockdownSend(conn, map[string]any{"Request": "GetValue", "Key": "UniqueDeviceID", "Label": "naga"}) != nil {
		return false
	}
	body, err := lockdownRecv(conn)
	if err != nil {
		return false
	}
	var msg map[string]any
	if _, err := plist.Unmarshal(body, &msg); err != nil {
		return false
	}
	return msg["Value"] == udid && msg["Error"] == nil
}
