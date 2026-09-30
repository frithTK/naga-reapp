package devices

import (
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"time"

	plist "howett.net/plist"
)

// errNotOnUSB means this udid is visible only over the network, so there is
// nothing to enable on the cable.
var errNotOnUSB = errors.New("not on usb")

var dialMuxFn = dialMux

var enableWifiFn = enableWifi

func (c *Client) allowWifi(ctx context.Context, devs []Device) {
	for _, d := range devs {
		if d.UDID == "" || d.Network {
			continue
		}
		if !c.beginWifi(d.UDID) {
			continue
		}
		err := enableWifiFn(ctx, d.UDID)
		if errors.Is(err, errNotOnUSB) {
			c.endWifi(d.UDID, false)
			continue
		}
		if err != nil {
			c.endWifi(d.UDID, false)
			if c.Log != nil {
				c.Log.Debug("подключение по Wi-Fi ещё не включено", "err", err)
			}
			continue
		}
		c.endWifi(d.UDID, true)
		if c.Log != nil {
			c.Log.Info("подключение по Wi-Fi включено")
		}
	}
}

func (c *Client) beginWifi(udid string) bool {
	c.wifiMu.Lock()
	defer c.wifiMu.Unlock()
	if _, ok := c.wifiDone[udid]; ok {
		return false
	}
	if c.wifiBusy[udid] {
		return false
	}
	if c.wifiBusy == nil {
		c.wifiBusy = map[string]bool{}
	}
	c.wifiBusy[udid] = true
	return true
}

func (c *Client) endWifi(udid string, ok bool) {
	c.wifiMu.Lock()
	defer c.wifiMu.Unlock()
	delete(c.wifiBusy, udid)
	if ok {
		if c.wifiDone == nil {
			c.wifiDone = map[string]struct{}{}
		}
		c.wifiDone[udid] = struct{}{}
	}
}

func enableWifi(ctx context.Context, udid string) error {
	return withLockdown(ctx, udid, lockdownSetWifi)
}

func withLockdown(ctx context.Context, udid string, fn func(io.ReadWriter) error) error {
	devID, err := usbDeviceID(ctx, udid)
	if err != nil {
		return err
	}
	pair, err := readPair(ctx, udid)
	if err != nil {
		return err
	}
	conn, err := dialMuxFn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(8 * time.Second))
	if err := muxConnect(conn, devID, lockdownPort); err != nil {
		return err
	}
	ssl, err := lockdownStart(conn, pair)
	if err != nil {
		return err
	}
	var rw io.ReadWriter = conn
	if ssl {
		tlsConn, err := sessionTLS(conn, pair)
		if err != nil {
			return err
		}
		defer tlsConn.Close()
		rw = tlsConn
	}
	return fn(rw)
}

func lockdownGetWifi(rw io.ReadWriter) (bool, error) {
	if err := lockdownSend(rw, map[string]any{
		"Label":   "naga",
		"Request": "GetValue",
		"Domain":  "com.apple.mobile.wireless_lockdown",
		"Key":     "EnableWifiConnections",
	}); err != nil {
		return false, err
	}
	payload, err := lockdownRecv(rw)
	if err != nil {
		return false, err
	}
	var resp struct {
		Error string `plist:"Error"`
		Value bool   `plist:"Value"`
	}
	if _, err := plist.Unmarshal(payload, &resp); err != nil {
		return false, err
	}
	if resp.Error != "" {
		return false, errors.New(resp.Error)
	}
	return resp.Value, nil
}

const lockdownPort = 32498 // byte-swapped 62078, the port usbmuxd expects

func usbDeviceID(ctx context.Context, udid string) (int, error) {
	conn, err := dialMuxFn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(4 * time.Second))
	if err := muxSend(conn, map[string]any{
		"MessageType":         "ListDevices",
		"ProgName":            "naga",
		"ClientVersionString": "naga",
	}); err != nil {
		return 0, err
	}
	payload, err := muxRecv(conn)
	if err != nil {
		return 0, err
	}
	var list struct {
		DeviceList []struct {
			DeviceID   int `plist:"DeviceID"`
			Properties struct {
				ConnectionType string `plist:"ConnectionType"`
				SerialNumber   string `plist:"SerialNumber"`
				DeviceID       int    `plist:"DeviceID"`
			} `plist:"Properties"`
		} `plist:"DeviceList"`
	}
	if _, err := plist.Unmarshal(payload, &list); err != nil {
		return 0, err
	}
	var usbID, emptyID int
	saw := false
	for _, d := range list.DeviceList {
		if !strings.EqualFold(d.Properties.SerialNumber, udid) {
			continue
		}
		saw = true
		id := d.DeviceID
		if id == 0 {
			id = d.Properties.DeviceID
		}
		switch strings.TrimSpace(d.Properties.ConnectionType) {
		case "":
			if emptyID == 0 {
				emptyID = id
			}
		default:
			if strings.EqualFold(d.Properties.ConnectionType, "USB") {
				usbID = id
			}
		}
	}
	if usbID != 0 {
		return usbID, nil
	}
	if emptyID != 0 {
		return emptyID, nil
	}
	if saw {
		return 0, errNotOnUSB
	}
	return 0, errNotOnUSB
}

type pairRecord struct {
	HostID          string `plist:"HostID"`
	SystemBUID      string `plist:"SystemBUID"`
	HostCertificate []byte `plist:"HostCertificate"`
	HostPrivateKey  []byte `plist:"HostPrivateKey"`
}

func readPair(ctx context.Context, udid string) (pairRecord, error) {
	conn, err := dialMuxFn(ctx)
	if err != nil {
		return pairRecord{}, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(4 * time.Second))
	if err := muxSend(conn, map[string]any{
		"MessageType":         "ReadPairRecord",
		"PairRecordID":        udid,
		"ProgName":            "naga",
		"ClientVersionString": "naga",
		"kLibUSBMuxVersion":   uint32(3),
	}); err != nil {
		return pairRecord{}, err
	}
	payload, err := muxRecv(conn)
	if err != nil {
		return pairRecord{}, err
	}
	var wrap struct {
		PairRecordData []byte `plist:"PairRecordData"`
		Number         uint32 `plist:"Number"`
	}
	if _, err := plist.Unmarshal(payload, &wrap); err != nil {
		return pairRecord{}, err
	}
	if len(wrap.PairRecordData) == 0 {
		return pairRecord{}, errors.New("пара ещё не создана")
	}
	var rec pairRecord
	if _, err := plist.Unmarshal(wrap.PairRecordData, &rec); err != nil {
		return pairRecord{}, err
	}
	if rec.HostID == "" || rec.SystemBUID == "" {
		return pairRecord{}, errors.New("пара ещё не создана")
	}
	return rec, nil
}

func muxConnect(conn net.Conn, deviceID, port int) error {
	if err := muxSend(conn, map[string]any{
		"MessageType":         "Connect",
		"DeviceID":            deviceID,
		"PortNumber":          port,
		"ProgName":            "naga",
		"ClientVersionString": "naga",
		"kLibUSBMuxVersion":   uint32(3),
	}); err != nil {
		return err
	}
	payload, err := muxRecv(conn)
	if err != nil {
		return err
	}
	var resp struct {
		Number uint32 `plist:"Number"`
	}
	if _, err := plist.Unmarshal(payload, &resp); err != nil {
		return err
	}
	if resp.Number != 0 {
		return fmt.Errorf("usbmux connect %d", resp.Number)
	}
	return nil
}

func lockdownStart(rw io.ReadWriter, pair pairRecord) (bool, error) {
	if err := lockdownSend(rw, map[string]any{
		"Label":           "naga",
		"ProtocolVersion": "2",
		"Request":         "StartSession",
		"HostID":          pair.HostID,
		"SystemBUID":      pair.SystemBUID,
	}); err != nil {
		return false, err
	}
	payload, err := lockdownRecv(rw)
	if err != nil {
		return false, err
	}
	var resp struct {
		Error            string `plist:"Error"`
		EnableSessionSSL bool   `plist:"EnableSessionSSL"`
	}
	if _, err := plist.Unmarshal(payload, &resp); err != nil {
		return false, err
	}
	if resp.Error != "" {
		return false, errors.New(resp.Error)
	}
	return resp.EnableSessionSSL, nil
}

func sessionTLS(conn net.Conn, pair pairRecord) (*tls.Conn, error) {
	cert, err := tls.X509KeyPair(pair.HostCertificate, pair.HostPrivateKey)
	if err != nil {
		return nil, err
	}
	tlsConn := tls.Client(conn, &tls.Config{
		InsecureSkipVerify: true,
		Certificates:       []tls.Certificate{cert},
		MaxVersion:         tls.VersionTLS12,
	})
	if err := tlsConn.Handshake(); err != nil {
		return nil, err
	}
	return tlsConn, nil
}

func lockdownSetWifi(rw io.ReadWriter) error {
	if err := lockdownSend(rw, map[string]any{
		"Label":   "naga",
		"Request": "SetValue",
		"Domain":  "com.apple.mobile.wireless_lockdown",
		"Key":     "EnableWifiConnections",
		"Value":   true,
	}); err != nil {
		return err
	}
	payload, err := lockdownRecv(rw)
	if err != nil {
		return err
	}
	var resp struct {
		Error string `plist:"Error"`
	}
	if _, err := plist.Unmarshal(payload, &resp); err != nil {
		return err
	}
	if resp.Error != "" {
		return errors.New(resp.Error)
	}
	return nil
}

func muxSend(w io.Writer, msg map[string]any) error {
	body, err := plist.Marshal(msg, plist.XMLFormat)
	if err != nil {
		return err
	}
	header := make([]byte, 16)
	binary.LittleEndian.PutUint32(header[0:4], uint32(16+len(body)))
	binary.LittleEndian.PutUint32(header[4:8], 1)
	binary.LittleEndian.PutUint32(header[8:12], 8)
	binary.LittleEndian.PutUint32(header[12:16], 1)
	if _, err := w.Write(header); err != nil {
		return err
	}
	_, err = w.Write(body)
	return err
}

func muxRecv(r io.Reader) ([]byte, error) {
	header := make([]byte, 16)
	if _, err := io.ReadFull(r, header); err != nil {
		return nil, err
	}
	n := binary.LittleEndian.Uint32(header[0:4])
	if n < 16 || n > 1<<20 {
		return nil, fmt.Errorf("usbmux length %d", n)
	}
	buf := make([]byte, n-16)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, err
	}
	return buf, nil
}

func lockdownSend(w io.Writer, msg map[string]any) error {
	body, err := plist.Marshal(msg, plist.XMLFormat)
	if err != nil {
		return err
	}
	var lenb [4]byte
	binary.BigEndian.PutUint32(lenb[:], uint32(len(body)))
	if _, err := w.Write(lenb[:]); err != nil {
		return err
	}
	_, err = w.Write(body)
	return err
}

func lockdownRecv(r io.Reader) ([]byte, error) {
	var lenb [4]byte
	if _, err := io.ReadFull(r, lenb[:]); err != nil {
		return nil, err
	}
	n := binary.BigEndian.Uint32(lenb[:])
	if n > 1<<20 {
		return nil, fmt.Errorf("lockdown length %d", n)
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, err
	}
	return buf, nil
}

func muxNetAddr() (string, string) {
	raw := strings.TrimSpace(os.Getenv("USBMUXD_SOCKET_ADDRESS"))
	if raw == "" {
		return defaultMuxAddr()
	}
	if i := strings.Index(raw, "://"); i >= 0 {
		scheme := strings.ToLower(raw[:i])
		rest := raw[i+3:]
		if scheme == "unix" {
			return "unix", rest
		}
		return "tcp", rest
	}
	if strings.HasPrefix(raw, "/") {
		return "unix", raw
	}
	return "tcp", raw
}

func dialMux(ctx context.Context) (net.Conn, error) {
	network, addr := muxNetAddr()
	var d net.Dialer
	conn, err := d.DialContext(ctx, network, addr)
	if err != nil {
		return nil, err
	}
	return conn, nil
}
