package devices

import (
	"context"
	"encoding/json"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	rerr "restore/core/errors"
	"restore/core/execx"
	"restore/core/rpc"
)

type Client struct {
	Bin    string
	Log    *slog.Logger
	Queue  *rpc.Serial
	Emit   func(event string, params any)
	IPADir string

	wifiMu   sync.Mutex
	wifiDone map[string]struct{}
	wifiBusy map[string]bool

	bridgeOnce  sync.Once
	bridgeSock  string
	commandEnv  []string
	boundTarget *Target
	checkRoute  func(context.Context) error
}

type Device struct {
	UDID           string `json:"udid"`
	Name           string `json:"name"`
	ProductType    string `json:"product_type"`
	Model          string `json:"model"`
	ProductVersion string `json:"product_version"`
	Network        bool   `json:"network"`
}

type Info struct {
	Device
	ActivationState   string `json:"activation_state,omitempty"`
	PasswordProtected bool   `json:"password_protected"`
	BatteryPercent    *int   `json:"battery_percent,omitempty"`
	BatteryCharging   *bool  `json:"battery_charging,omitempty"`
	DiskTotal         *int64 `json:"disk_total,omitempty"`
	DiskFree          *int64 `json:"disk_free,omitempty"`
	Family            string `json:"family,omitempty"`
}

type App struct {
	Name            string `json:"name"`
	BundleID        string `json:"bundle_id"`
	Version         string `json:"version"`
	Build           string `json:"build,omitempty"`
	ApplicationDSID string `json:"application_dsid,omitempty"`
}

func (c *Client) run(ctx context.Context, args []string, timeout time.Duration) execx.Result {
	var res execx.Result
	err := c.Queue.Do(ctx, func() error {
		if c.checkRoute != nil {
			if err := c.checkRoute(ctx); err != nil {
				return err
			}
		}
		res = execx.Run(ctx, c.Bin, args, execx.Options{Timeout: timeout, Env: c.iosEnv()})
		return nil
	})
	if err != nil {
		res.Code = -1
		if c.boundTarget != nil {
			res.Err = err
		} else {
			res.Err = rerr.New(rerr.Cancelled, "операция с телефоном отменена")
		}
	}
	return res
}

func (c *Client) List(ctx context.Context) ([]Device, error) {
	devs, err := listWithStackRecovery(ctx, c.listOnce, appleUSBPresent, startUsbmuxd)
	if err != nil {
		return nil, err
	}
	if c.boundTarget == nil {
		c.allowWifi(ctx, devs)
	}
	return devs, nil
}

func listWithStackRecovery(ctx context.Context, list func(context.Context) ([]Device, error), present func() bool, start func(context.Context) error) ([]Device, error) {
	devs, err := list(ctx)
	if isMissingStack(err) {
		// An idle USB daemon may exit after the last phone is unplugged.
		// Do not start services or ask for system privileges without a USB phone.
		if !present() {
			return []Device{}, nil
		}
		_ = start(ctx)
		devs, err = list(ctx)
	}
	if isMissingStack(err) && !present() {
		return []Device{}, nil
	}
	return devs, err
}

func (c *Client) listOnce(ctx context.Context) ([]Device, error) {
	res := c.run(ctx, []string{"list", "--details"}, 15*time.Second)
	if err := deviceErr(res); err != nil {
		if e, ok := err.(*rerr.E); ok && e.Code == rerr.InstallFailed {
			return nil, rerr.New(rerr.DeviceDiscoveryFailed, "не удалось проверить подключение iPhone").WithRetry().WithRaw(e.Raw)
		}
		return nil, err
	}
	devs, err := parseList(res.Stdout, res.Stderr)
	if err != nil {
		if e := rerr.MapDevice(res.Combined()); e != nil {
			return nil, e
		}
		return nil, rerr.New(rerr.AppleServiceChanged, "не удалось разобрать список устройств").WithRaw(res.Combined())
	}
	return devs, nil
}

func (c *Client) Info(ctx context.Context, udid string) (*Info, error) {
	if udid == "" {
		return nil, rerr.New(rerr.DeviceNotFound, "не выбран телефон")
	}
	res := c.run(ctx, []string{"info", "--udid=" + udid}, 15*time.Second)
	if err := deviceErr(res); err != nil {
		return nil, err
	}
	info, err := parseInfo(res.Stdout, udid)
	if err != nil {
		return nil, rerr.New(rerr.AppleServiceChanged, "не удалось разобрать info устройства").WithRaw(res.Combined())
	}
	c.fillExtras(ctx, udid, info)
	if c.boundTarget == nil {
		c.allowWifi(ctx, []Device{{UDID: udid, Network: info.Network}})
	}
	return info, nil
}

func (c *Client) fillExtras(ctx context.Context, udid string, info *Info) {
	if bat := c.run(ctx, []string{"batterycheck", "--udid=" + udid}, 8*time.Second); bat.Code == 0 {
		parseBattery(bat.Stdout, info)
	}
	if disk := c.run(ctx, []string{"diskspace", "--udid=" + udid}, 8*time.Second); disk.Code == 0 {
		parseDisk(disk.Stdout, info)
	}
}

func (c *Client) Apps(ctx context.Context, udid string, system bool) ([]App, error) {
	if udid == "" {
		return nil, rerr.New(rerr.DeviceNotFound, "не выбран телефон")
	}
	args := []string{"apps", "--udid=" + udid}
	if system {
		args = append(args, "--system")
	}
	res := c.run(ctx, args, 30*time.Second)
	if err := deviceErr(res); err != nil {
		if e, ok := err.(*rerr.E); ok && e.Code == rerr.InstallFailed {
			return nil, rerr.New(rerr.Internal, "не удалось прочитать приложения на телефоне").WithRaw(e.Raw)
		}
		return nil, err
	}
	return parseApps(res.Stdout), nil
}

func deviceErr(res execx.Result) error {
	if err, ok := res.Err.(*rerr.E); ok {
		return err
	}
	combined := res.Combined()
	if res.Code == 0 {
		if e := rerr.MapDevice(combined); e != nil && e.Code == rerr.EnvMissingDeviceStack {
			return e
		}
		return nil
	}
	if e := rerr.MapDevice(combined); e != nil {
		return e
	}
	return rerr.New(rerr.Internal, "команда к устройству завершилась с кодом "+itoa(res.Code)).WithRaw(combined)
}

func parseList(stdout, stderr string) ([]Device, error) {
	raw := execx.FirstJSON(stdout)
	if raw == "" {
		raw = execx.FirstJSON(stderr)
	}
	if raw == "" {
		if e := rerr.MapDevice(stdout + "\n" + stderr); e != nil {
			return nil, e
		}
		return []Device{}, nil
	}
	var asStrings []string
	if json.Unmarshal([]byte(raw), &asStrings) == nil {
		out := make([]Device, 0, len(asStrings))
		for _, u := range asStrings {
			out = append(out, Device{UDID: u})
		}
		return out, nil
	}
	var arr []map[string]any
	if json.Unmarshal([]byte(raw), &arr) == nil {
		return collapseDevices(arr), nil
	}
	var obj map[string]any
	if json.Unmarshal([]byte(raw), &obj) == nil {
		if u, ok := strVal(obj, "udid", "UDID", "UniqueDeviceID"); ok && u != "" {
			return []Device{deviceFromMap(obj)}, nil
		}
		for _, key := range []string{"deviceList", "devices", "list"} {
			if v, ok := obj[key]; ok {
				b, _ := json.Marshal(v)
				return parseList(string(b), "")
			}
		}
	}
	return nil, rerr.New(rerr.AppleServiceChanged, "неожиданный формат ios list")
}

func parseInfo(stdout, udid string) (*Info, error) {
	raw := execx.FirstJSON(stdout)
	if raw == "" {
		return nil, rerr.New(rerr.AppleServiceChanged, "пустой ответ ios info")
	}
	var m map[string]any
	if json.Unmarshal([]byte(raw), &m) != nil {
		return nil, rerr.New(rerr.AppleServiceChanged, "не JSON в ios info")
	}
	d := deviceFromMap(m)
	if d.UDID == "" {
		d.UDID = udid
	}
	info := &Info{Device: d}
	if className, ok := strVal(m, "DeviceClass", "deviceClass"); ok {
		info.Family = familyFromClass(className)
	}
	info.ActivationState, _ = strVal(m, "ActivationState")
	if v, ok := m["PasswordProtected"]; ok {
		switch t := v.(type) {
		case bool:
			info.PasswordProtected = t
		case string:
			info.PasswordProtected = strings.EqualFold(t, "true")
		}
	}
	return info, nil
}

func parseApps(stdout string) []App {
	raw := execx.FirstJSON(stdout)
	if raw == "" {
		return nil
	}
	var arr []map[string]any
	if json.Unmarshal([]byte(raw), &arr) != nil {
		var obj map[string]any
		if json.Unmarshal([]byte(raw), &obj) == nil {
			for _, v := range obj {
				if inner, ok := v.([]any); ok {
					for _, item := range inner {
						if m, ok := item.(map[string]any); ok {
							arr = append(arr, m)
						}
					}
				}
			}
		}
	}
	out := make([]App, 0, len(arr))
	for _, m := range arr {
		a := App{}
		a.BundleID, _ = strVal(m, "CFBundleIdentifier", "bundleId", "BundleIdentifier")
		a.Name, _ = strVal(m, "CFBundleDisplayName", "CFBundleName", "name")
		a.Version, _ = strVal(m, "CFBundleShortVersionString", "Version")
		a.Build, _ = strVal(m, "CFBundleVersion")
		a.ApplicationDSID, _ = strVal(m, "ApplicationDSID", "applicationDSID")
		if a.BundleID == "" && a.Name == "" {
			continue
		}
		out = append(out, a)
	}
	return out
}

func familyFromClass(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "iphone":
		return "iphone"
	case "ipad":
		return "ipad"
	default:
		return ""
	}
}

func deviceFromMap(m map[string]any) Device {
	d := Device{}
	d.UDID, _ = strVal(m, "udid", "Udid", "UDID", "UniqueDeviceID", "SerialNumber")
	d.Name, _ = strVal(m, "deviceName", "DeviceName", "name")
	d.ProductType, _ = strVal(m, "productType", "ProductType")
	d.ProductVersion, _ = strVal(m, "productVersion", "ProductVersion")
	d.Model = MarketingName(d.ProductType)
	if conn, ok := strVal(m, "ConnectionType"); ok {
		d.Network = connectionIsNetwork(conn)
	}
	return d
}

func connectionIsNetwork(conn string) bool {
	s := strings.TrimSpace(conn)
	return s != "" && !strings.EqualFold(s, "USB")
}

func collapseDevices(arr []map[string]any) []Device {
	type acc struct {
		dev   Device
		usb   bool
		other bool
	}
	order := make([]string, 0, len(arr))
	by := map[string]*acc{}
	for _, m := range arr {
		d := deviceFromMap(m)
		if d.UDID == "" {
			continue
		}
		a := by[d.UDID]
		if a == nil {
			a = &acc{dev: d}
			by[d.UDID] = a
			order = append(order, d.UDID)
		} else {
			a.dev = fillBlankDevice(a.dev, d)
		}
		conn, _ := strVal(m, "ConnectionType")
		switch {
		case strings.EqualFold(strings.TrimSpace(conn), "USB"):
			a.usb = true
		case strings.TrimSpace(conn) != "":
			a.other = true
		}
	}
	out := make([]Device, 0, len(order))
	for _, id := range order {
		a := by[id]
		a.dev.Network = a.other && !a.usb
		out = append(out, a.dev)
	}
	return out
}

func fillBlankDevice(dst, src Device) Device {
	if dst.Name == "" {
		dst.Name = src.Name
	}
	if dst.ProductType == "" {
		dst.ProductType = src.ProductType
		dst.Model = src.Model
	}
	if dst.ProductVersion == "" {
		dst.ProductVersion = src.ProductVersion
	}
	return dst
}

func lookupCI(m map[string]any, key string) (any, bool) {
	if v, ok := m[key]; ok {
		return v, true
	}
	want := strings.ToLower(key)
	for k, v := range m {
		if strings.EqualFold(k, want) || strings.ToLower(k) == want {
			return v, true
		}
	}
	return nil, false
}

func strVal(m map[string]any, keys ...string) (string, bool) {
	for _, k := range keys {
		v, ok := lookupCI(m, k)
		if !ok {
			continue
		}
		switch t := v.(type) {
		case string:
			return t, true
		case float64:
			return jsonNumber(t), true
		case json.Number:
			return t.String(), true
		}
	}
	return "", false
}

func jsonNumber(f float64) string {
	s, _ := json.Marshal(f)
	return strings.Trim(string(s), `"`)
}

func parseBattery(stdout string, info *Info) {
	raw := execx.FirstJSON(stdout)
	if raw == "" {
		return
	}
	var m map[string]any
	if json.Unmarshal([]byte(raw), &m) != nil {
		return
	}
	if n, ok := numberVal(m, "BatteryCurrentCapacity", "CurrentCapacity", "level", "percent", "BatteryPercent"); ok {
		v := int(n)
		if v > 100 {
			v = 100
		}
		info.BatteryPercent = &v
	}
	if b, ok := boolVal(m, "BatteryIsCharging", "IsCharging", "charging", "ExternalConnected", "FullyCharged"); ok {
		info.BatteryCharging = &b
	}
}

func parseDisk(stdout string, info *Info) {
	raw := execx.FirstJSON(stdout)
	if raw == "" {
		return
	}
	var m map[string]any
	if json.Unmarshal([]byte(raw), &m) != nil {
		return
	}
	if n, ok := numberVal(m, "TotalDataCapacity", "TotalDiskCapacity", "TotalBytes", "total"); ok && n > 0 {
		v := int64(n)
		info.DiskTotal = &v
	}
	if n, ok := numberVal(m, "AmountDataAvailable", "FreeBytes", "free", "Free"); ok {
		v := int64(n)
		info.DiskFree = &v
	}
}

func numberVal(m map[string]any, keys ...string) (float64, bool) {
	for _, k := range keys {
		v, ok := lookupCI(m, k)
		if !ok {
			continue
		}
		switch t := v.(type) {
		case float64:
			return t, true
		case json.Number:
			n, err := t.Float64()
			return n, err == nil
		case string:
			n, err := strconv.ParseFloat(t, 64)
			return n, err == nil
		}
	}
	return 0, false
}

func boolVal(m map[string]any, keys ...string) (bool, bool) {
	for _, k := range keys {
		v, ok := lookupCI(m, k)
		if !ok {
			continue
		}
		switch t := v.(type) {
		case bool:
			return t, true
		case string:
			return strings.EqualFold(t, "true"), true
		}
	}
	return false, false
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	sign := ""
	if n < 0 {
		sign = "-"
		n = -n
	}
	var b [16]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return sign + string(b[i:])
}
