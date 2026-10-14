package devices

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	plist "howett.net/plist"
	rerr "restore/core/errors"
)

const targetMuxID = 1

type muxRoute struct {
	entry map[string]any
	ip    string // Nonempty only for the Linux mDNS route, frozen for this session.
}

type targetMux struct {
	ctx              context.Context
	cancel           context.CancelFunc
	target           Target
	route            muxRoute
	network, address string
	listener         net.Listener
	uri              string
	cleanup          func()
	once             sync.Once
	mu               sync.Mutex
	closed           bool
	connections      map[net.Conn]struct{}
	wg               sync.WaitGroup
}

func unavailableTransport() error {
	return rerr.New("DEVICE_TRANSPORT_UNAVAILABLE", "выбранное соединение с iPhone недоступно")
}

func openTargetMux(ctx context.Context, target Target) (*targetMux, error) {
	if err := target.Validate(); err != nil {
		return nil, err
	}
	network, address := targetMuxUpstream()
	entries, err := listMux(ctx, network, address)
	if err != nil {
		return nil, rerr.New(rerr.EnvMissingDeviceStack, "стек Apple недоступен")
	}
	var route muxRoute
	for _, entry := range entries {
		if matchesMuxEntry(entry, target) {
			route.entry = entry
			break
		}
	}
	if route.entry == nil && target.Transport == TransportNetwork {
		route.ip = findTargetNetwork(ctx, target.UDID)
		if route.ip != "" {
			route.entry = map[string]any{"DeviceID": targetMuxID,
				"Properties": map[string]any{"SerialNumber": target.UDID,
					"DeviceID": targetMuxID, "ConnectionType": "Network"}}
		}
	}
	if route.entry == nil {
		return nil, unavailableTransport()
	}
	listener, uri, cleanup, err := listenTargetMux()
	if err != nil {
		return nil, rerr.New(rerr.EnvMissingDeviceStack, "не удалось открыть соединение с Apple")
	}
	owner, cancel := context.WithCancel(ctx)
	m := &targetMux{ctx: owner, cancel: cancel, target: target, route: route,
		network: network, address: address, listener: listener, uri: uri,
		cleanup: cleanup, connections: map[net.Conn]struct{}{}}
	m.wg.Add(1)
	go m.accept()
	context.AfterFunc(owner, m.close)
	return m, nil
}

func matchesMuxEntry(entry map[string]any, target Target) bool {
	props, _ := entry["Properties"].(map[string]any)
	id, _ := props["SerialNumber"].(string)
	kind, _ := props["ConnectionType"].(string)
	return id == target.UDID && ((target.Transport == TransportUSB && kind == "USB") ||
		(target.Transport == TransportNetwork && kind == "Network")) && muxNumber(entry["DeviceID"]) > 0
}

func muxNumber(v any) uint64 {
	switch n := v.(type) {
	case uint64:
		return n
	case int64:
		if n > 0 {
			return uint64(n)
		}
	case int:
		if n > 0 {
			return uint64(n)
		}
	}
	return 0
}

func readTargetFrame(r io.Reader) ([]byte, map[string]any, error) {
	header := make([]byte, 16)
	if _, err := io.ReadFull(r, header); err != nil {
		return nil, nil, err
	}
	length := binary.LittleEndian.Uint32(header)
	if length < 16 || length > 1<<20 || binary.LittleEndian.Uint32(header[4:]) != 1 || binary.LittleEndian.Uint32(header[8:]) != 8 {
		return nil, nil, io.ErrUnexpectedEOF
	}
	body := make([]byte, length-16)
	if _, err := io.ReadFull(r, body); err != nil {
		return nil, nil, err
	}
	var msg map[string]any
	if _, err := plist.Unmarshal(body, &msg); err != nil {
		return nil, nil, err
	}
	return append(header, body...), msg, nil
}

func writeTargetFrame(w io.Writer, request []byte, msg map[string]any) error {
	body, err := plist.Marshal(msg, plist.XMLFormat)
	if err != nil {
		return err
	}
	header := append([]byte(nil), request[:16]...)
	binary.LittleEndian.PutUint32(header, uint32(16+len(body)))
	_, err = io.Copy(w, bytes.NewReader(append(header, body...)))
	return err
}

func dialTargetMux(ctx context.Context, network, address string) (net.Conn, error) {
	return (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, network, address)
}

func listOnMux(conn net.Conn) ([]map[string]any, error) {
	header := make([]byte, 16)
	binary.LittleEndian.PutUint32(header[4:], 1)
	binary.LittleEndian.PutUint32(header[8:], 8)
	binary.LittleEndian.PutUint32(header[12:], 1)
	if err := writeTargetFrame(conn, header, map[string]any{"MessageType": "ListDevices", "ProgName": "naga"}); err != nil {
		return nil, err
	}
	_, msg, err := readTargetFrame(conn)
	if err != nil {
		return nil, err
	}
	list, ok := msg["DeviceList"].([]any)
	if !ok {
		return nil, io.ErrUnexpectedEOF
	}
	entries := make([]map[string]any, 0, len(list))
	for _, item := range list {
		if entry, ok := item.(map[string]any); ok {
			entries = append(entries, entry)
		}
	}
	return entries, nil
}

func listMux(ctx context.Context, network, address string) ([]map[string]any, error) {
	conn, err := dialTargetMux(ctx, network, address)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	_ = conn.SetDeadline(time.Now().Add(4 * time.Second))
	return listOnMux(conn)
}

func (m *targetMux) matchesRoute(entries []map[string]any) bool {
	want := muxNumber(m.route.entry["DeviceID"])
	for _, entry := range entries {
		if matchesMuxEntry(entry, m.target) && muxNumber(entry["DeviceID"]) == want {
			return true
		}
	}
	return false
}

func (m *targetMux) check(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if m.route.ip != "" {
		if targetNetworkMatches(ctx, m.route.ip, m.target.UDID) {
			return nil
		}
		return unavailableTransport()
	}
	entries, err := listMux(ctx, m.network, m.address)
	if err != nil || !m.matchesRoute(entries) {
		return unavailableTransport()
	}
	return nil
}

func (m *targetMux) environment() []string {
	env := make([]string, 0, len(os.Environ())+1)
	for _, line := range os.Environ() {
		name, _, _ := strings.Cut(line, "=")
		if !strings.EqualFold(name, "USBMUXD_SOCKET_ADDRESS") {
			env = append(env, line)
		}
	}
	return append(env, "USBMUXD_SOCKET_ADDRESS="+m.uri)
}

func (m *targetMux) track(conn net.Conn) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || len(m.connections) >= 64 {
		_ = conn.Close()
		return false
	}
	m.connections[conn] = struct{}{}
	return true
}

func (m *targetMux) forget(conn net.Conn) {
	_ = conn.Close()
	m.mu.Lock()
	delete(m.connections, conn)
	m.mu.Unlock()
}

func (m *targetMux) accept() {
	defer m.wg.Done()
	for {
		conn, err := m.listener.Accept()
		if err != nil {
			return
		}
		if !m.track(conn) {
			continue
		}
		m.wg.Add(1)
		go func() { defer m.wg.Done(); defer m.forget(conn); m.serve(conn) }()
	}
}

func (m *targetMux) close() {
	m.once.Do(func() {
		m.cancel()
		_ = m.listener.Close()
		m.mu.Lock()
		m.closed = true
		for conn := range m.connections {
			_ = conn.Close()
		}
		m.mu.Unlock()
		m.wg.Wait()
		m.cleanup()
	})
}

func (m *targetMux) upstream() (net.Conn, error) {
	conn, err := dialTargetMux(m.ctx, m.network, m.address)
	if err != nil {
		return nil, err
	}
	if !m.track(conn) {
		return nil, io.EOF
	}
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	return conn, nil
}

func (m *targetMux) serve(client net.Conn) {
	for {
		_ = client.SetDeadline(time.Now().Add(10 * time.Second))
		raw, msg, err := readTargetFrame(client)
		if err != nil {
			return
		}
		switch msg["MessageType"] {
		case "ListDevices":
			list := []any{}
			if m.check(m.ctx) == nil {
				list = append(list, m.route.entry)
			}
			if writeTargetFrame(client, raw, map[string]any{"DeviceList": list}) != nil {
				return
			}
		case "Connect":
			if muxNumber(msg["DeviceID"]) != muxNumber(m.route.entry["DeviceID"]) {
				_ = writeTargetFrame(client, raw, map[string]any{"Number": uint64(2)})
				return
			}
			m.connect(client, raw, msg)
			return
		case "ReadPairRecord":
			if msg["PairRecordID"] != m.target.UDID {
				return
			}
			if !m.forward(client, raw) {
				return
			}
		case "ReadBUID":
			if !m.forward(client, raw) {
				return
			}
		default:
			// Do not expose unfiltered Listen or mutate pairing/configuration.
			_ = writeTargetFrame(client, raw, map[string]any{"Number": uint64(1)})
			return
		}
	}
}

func (m *targetMux) forward(client net.Conn, raw []byte) bool {
	up, err := m.upstream()
	if err != nil {
		return false
	}
	defer m.forget(up)
	if _, err := up.Write(raw); err != nil {
		return false
	}
	response, _, err := readTargetFrame(up)
	if err != nil {
		return false
	}
	copy(response[12:16], raw[12:16])
	_, err = client.Write(response)
	return err == nil
}

func (m *targetMux) connect(client net.Conn, raw []byte, msg map[string]any) {
	var up net.Conn
	var err error
	if m.route.ip != "" {
		if m.check(m.ctx) != nil {
			_ = writeTargetFrame(client, raw, map[string]any{"Number": uint64(2)})
			return
		}
		port := int(muxNumber(msg["PortNumber"]))
		if port < 1 || port > 65535 {
			return
		}
		port = int(uint16(port)<<8 | uint16(port)>>8)
		up, err = dialTargetMux(m.ctx, "tcp", net.JoinHostPort(m.route.ip, itoa(port)))
		if err != nil {
			_ = writeTargetFrame(client, raw, map[string]any{"Number": uint64(3)})
			return
		}
		if !m.track(up) {
			return
		}
		defer m.forget(up)
		if writeTargetFrame(client, raw, map[string]any{"Number": uint64(0)}) != nil {
			return
		}
	} else {
		up, err = m.upstream()
		if err != nil {
			return
		}
		defer m.forget(up)
		// Check and Connect use the same daemon connection. A daemon restart
		// cannot silently substitute a newly reused DeviceID between sockets.
		entries, err := listOnMux(up)
		if err != nil || !m.matchesRoute(entries) {
			_ = writeTargetFrame(client, raw, map[string]any{"Number": uint64(2)})
			return
		}
		if _, err := up.Write(raw); err != nil {
			return
		}
		response, reply, err := readTargetFrame(up)
		if err != nil {
			return
		}
		copy(response[12:16], raw[12:16])
		if _, err := client.Write(response); err != nil {
			return
		}
		if number, ok := reply["Number"].(uint64); !ok || number != 0 {
			return
		}
	}
	_ = client.SetDeadline(time.Time{})
	_ = up.SetDeadline(time.Time{})
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); _, _ = io.Copy(up, client); _ = up.Close() }()
	go func() { defer wg.Done(); _, _ = io.Copy(client, up); _ = client.Close() }()
	wg.Wait()
}
