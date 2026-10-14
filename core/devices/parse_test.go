package devices

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func testdata(name string) string {
	_, file, _, _ := runtime.Caller(0)
	b, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "testdata", name))
	if err != nil {
		panic(err)
	}
	return string(b)
}

func TestParseListUdidPascalCase(t *testing.T) {
	devs, err := parseList(testdata("ios_list_details.json"), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(devs) != 1 {
		t.Fatalf("len %d", len(devs))
	}
	d := devs[0]
	if d.UDID != "00008120-000171243E44A01E" {
		t.Fatalf("udid %q", d.UDID)
	}
	if d.ProductType != "iPhone15,4" {
		t.Fatalf("type %q", d.ProductType)
	}
	if d.ProductVersion != "27.0" {
		t.Fatalf("ios %q", d.ProductVersion)
	}
	if d.Model != "iPhone 15" {
		t.Fatalf("model %q", d.Model)
	}
	if d.Network {
		t.Fatal("usb list is not network")
	}
}

func TestParseListNetworkAndCable(t *testing.T) {
	net, err := parseList(`[{"Udid":"net-1","ConnectionType":"Network"}]`, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(net) != 1 || !net[0].Network {
		t.Fatalf("network %+v", net)
	}
	for _, raw := range []string{
		`[{"Udid":"mix-1","ConnectionType":"Network"},{"Udid":"mix-1","ConnectionType":"USB"}]`,
		`[{"Udid":"mix-1","ConnectionType":"usb"},{"Udid":"mix-1","ConnectionType":"Network"}]`,
	} {
		mix, err := parseList(raw, "")
		if err != nil {
			t.Fatal(err)
		}
		if len(mix) != 1 || mix[0].Network || mix[0].UDID != "mix-1" {
			t.Fatalf("cable wins %+v", mix)
		}
	}
	plain, err := parseList(`["abc"]`, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(plain) != 1 || plain[0].UDID != "abc" || plain[0].Network {
		t.Fatalf("plain %+v", plain)
	}
}

func TestParseInfoFamily(t *testing.T) {
	info, err := parseInfo(`{"DeviceClass":"iPhone","ProductType":"iPad14,1","ProductVersion":"17.0"}`, "u")
	if err != nil {
		t.Fatal(err)
	}
	if info.Family != "iphone" {
		t.Fatalf("family %q", info.Family)
	}
	bare, err := parseInfo(`{"ProductType":"iPhone15,4","ProductVersion":"27.0"}`, "u")
	if err != nil {
		t.Fatal(err)
	}
	if bare.Family != "" {
		t.Fatalf("product type must not imply family, got %q", bare.Family)
	}
}

func TestParseBatteryPascalCase(t *testing.T) {
	info := &Info{}
	parseBattery(`{"BatteryCurrentCapacity":77,"BatteryIsCharging":true}`, info)
	if info.BatteryPercent == nil || *info.BatteryPercent != 77 {
		t.Fatalf("percent %+v", info.BatteryPercent)
	}
	if info.BatteryCharging == nil || !*info.BatteryCharging {
		t.Fatalf("charging %+v", info.BatteryCharging)
	}
}

func TestParseGoIOS132DiskspaceFields(t *testing.T) {
	info := &Info{}
	parseDisk(`{"BlockSize":4096,"FreeBytes":40000000000,"TotalBytes":128000000000}`, info)
	if info.DiskFree == nil || *info.DiskFree != 40000000000 || info.DiskTotal == nil || *info.DiskTotal != 128000000000 {
		t.Fatal("go-ios diskspace byte fields were not recognized")
	}
	info = &Info{}
	parseDisk(`{"AmountDataAvailable":42}`, info)
	if info.DiskTotal != nil {
		t.Fatal("free capacity treated as total capacity")
	}
}
