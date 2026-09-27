package ipa

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"

	plist "howett.net/plist"
)

func TestExpectedShort(t *testing.T) {
	path := writeIPA(t, xmlInfoPlist("com.naga.demo", "2.0", "2", "12.0"), false, false)
	if err := ExpectedShort(path, "1.0"); err == nil {
		t.Fatal("expected mismatch")
	}
	if err := ExpectedShort(path, ""); err != nil {
		t.Fatal(err)
	}
	if err := ExpectedShort(path, "1.2"); err == nil {
		t.Fatal("1.2 must not match 2.0")
	}
	path12 := writeIPA(t, xmlInfoPlist("com.naga.demo", "1.2.0", "3", "12.0"), false, false)
	if err := ExpectedShort(path12, "1.2"); err != nil {
		t.Fatal(err)
	}
}

func TestInspectIPadFamily(t *testing.T) {
	plist := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>com.naga.ipad</string>
<key>CFBundleShortVersionString</key><string>1.0</string>
<key>MinimumOSVersion</key><string>17.0</string>
<key>UIDeviceFamily</key><array><integer>2</integer></array>
</dict></plist>`)
	path := writeIPA(t, plist, false, false)
	info, err := Inspect(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(info.DeviceFamilies) != 1 || info.DeviceFamilies[0] != "ipad" {
		t.Fatalf("families %+v", info.DeviceFamilies)
	}
	if info.Size <= 0 {
		t.Fatal("size")
	}
}

func TestInspectTinyIPA(t *testing.T) {
	path := writeIPA(t, xmlInfoPlist("com.naga.demo", "1.0", "1", "12.0"), true, true)
	info, err := Inspect(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.BundleID != "com.naga.demo" || info.ShortVersion != "1.0" || info.MinimumOS != "12.0" {
		t.Fatalf("%+v", info)
	}
	if !info.HasITunesMetadata || !info.HasSinf {
		t.Fatalf("flags %+v", info)
	}
}

func TestInspectTestdataFixture(t *testing.T) {
	info, err := Inspect(filepath.Join("testdata", "tiny.ipa"))
	if err != nil {
		t.Fatal(err)
	}
	if info.BundleID != "com.naga.demo" || info.MinimumOS != "12.0" {
		t.Fatalf("%+v", info)
	}
}

func TestInspectZipWithoutPayload(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "plain.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("readme.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("hi"))
	_ = zw.Close()
	_ = f.Close()
	if _, err := Inspect(path); err == nil {
		t.Fatal("expected error")
	}
}

func TestInspectBinaryPlist(t *testing.T) {
	raw, err := plist.Marshal(map[string]any{
		"CFBundleIdentifier":         "com.naga.bin",
		"CFBundleShortVersionString": "2.0",
		"CFBundleVersion":            "2",
		"MinimumOSVersion":           "17.6",
	}, plist.BinaryFormat)
	if err != nil {
		t.Fatal(err)
	}
	path := writeIPA(t, raw, false, false)
	info, err := Inspect(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.BundleID != "com.naga.bin" || info.MinimumOS != "17.6" {
		t.Fatalf("%+v", info)
	}
}

func xmlInfoPlist(bundle, short, build, minOS string) []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleIdentifier</key><string>` + bundle + `</string>
	<key>CFBundleShortVersionString</key><string>` + short + `</string>
	<key>CFBundleVersion</key><string>` + build + `</string>
	<key>MinimumOSVersion</key><string>` + minOS + `</string>
</dict>
</plist>`)
}

func writeIPA(t *testing.T, infoPlist []byte, meta, sinf bool) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "tiny.ipa")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("Payload/Demo.app/Info.plist")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(infoPlist); err != nil {
		t.Fatal(err)
	}
	if meta {
		w, err = zw.Create("iTunesMetadata.plist")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(`<?xml version="1.0"?><plist version="1.0"><dict></dict></plist>`))
	}
	if sinf {
		w, err = zw.Create("Payload/Demo.app/SC_Info/Demo.sinf")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte{0, 1, 2})
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}
