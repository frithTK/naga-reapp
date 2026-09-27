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
