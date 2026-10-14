package downloads

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLegacyLibraryReadsDisplayInfoWithoutChangingOwnership(t *testing.T) {
	folder := t.TempDir()
	filename := filepath.Join(folder, "979100289_887730215.ipa")
	writeTinyIPA(t, filename, "com.naga.demo", true)
	if err := WriteSidecar(filename, Sidecar{AppID: 979100289, VersionID: "887730215", Email: "synthetic@example.invalid"}); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(filename + ".json")
	items, err := List(folder)
	if err != nil || len(items) != 1 {
		t.Fatal(err)
	}
	item := items[0]
	if item.Name != "Demo" || item.BundleID != "com.naga.demo" || item.Version != "1.2" || item.AppID != 979100289 || item.Email != "synthetic@example.invalid" {
		t.Fatalf("legacy package not hydrated: %+v", item)
	}
	after, _ := os.ReadFile(filename + ".json")
	if !bytes.Equal(before, after) {
		t.Fatal("display refresh changed ownership metadata")
	}
}

func TestIconCacheReplacesInvalidDataAndStaysPrivate(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "icons", "9.png")
	os.MkdirAll(filepath.Dir(filename), 0o700)
	os.WriteFile(filename, []byte("not an image"), 0o600)
	if CachedIcon(filename) != "" {
		t.Fatal("broken icon is treated as cached")
	}
	img := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	var raw bytes.Buffer
	png.Encode(&raw, img)
	if StoreIcon(filename, raw.Bytes()) != filename || CachedIcon(filename) != filename {
		t.Fatal("cache was not repaired")
	}
	info, err := os.Stat(filename)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatal("icon cache permissions", err)
	}
}

func TestImportRequiresPlist(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(t.TempDir(), "Приложение.ipa")
	if err := os.WriteFile(src, []byte("not a zip"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Import(dir, src); err == nil {
		t.Fatal("expected reject")
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Fatal("copy left behind")
	}
	if _, err := os.Stat(src); err != nil {
		t.Fatal(err)
	}
}

func TestImportSidecarAndSinf(t *testing.T) {
	dir := t.TempDir()
	srcDir := t.TempDir()
	plain := filepath.Join(srcDir, "plain.ipa")
	writeTinyIPA(t, plain, "com.naga.demo", false)
	got, err := Import(dir, plain)
	if err != nil {
		t.Fatal(err)
	}
	if got.HasSinf || got.Name != "Demo" || got.Version != "1.2" || got.BundleID != "com.naga.demo" {
		t.Fatalf("%+v", got)
	}
	if _, err := os.Stat(plain); err != nil {
		t.Fatal("source moved")
	}
	if _, err := Import(dir, plain); err == nil {
		t.Fatal("must not replace")
	}
	with := filepath.Join(srcDir, "signed.ipa")
	writeTinyIPA(t, with, "com.naga.signed", true)
	signed, err := Import(dir, with)
	if err != nil || !signed.HasSinf {
		t.Fatalf("%v %+v", err, signed)
	}
}

func writeTinyIPA(t *testing.T, path, bundle string, sinf bool) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("Payload/Demo.app/Info.plist")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>` + bundle + `</string>
<key>CFBundleDisplayName</key><string>Demo</string>
<key>CFBundleShortVersionString</key><string>1.2</string>
</dict></plist>`))
	if sinf {
		sw, err := zw.Create("Payload/Demo.app/SC_Info/Demo.sinf")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = sw.Write([]byte{1, 2, 3})
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestAllowInstall(t *testing.T) {
	if AllowInstall("a@x.com", "b@x.com") {
		t.Fatal("A against B")
	}
	if AllowInstall("a@x.com", "") {
		t.Fatal("A against empty session")
	}
	if !AllowInstall("A@x.com", "a@x.com") {
		t.Fatal("case")
	}
	if !AllowInstall("", "b@x.com") {
		t.Fatal("local import")
	}
}

func TestSidecarKeepsEmail(t *testing.T) {
	dir := t.TempDir()
	ipa := filepath.Join(dir, "app.ipa")
	if err := os.WriteFile(ipa, []byte("ipa"), 0o600); err != nil {
		t.Fatal(err)
	}
	WriteSidecar(ipa, Sidecar{Name: "Demo", Version: "1", Email: "a@x.com"})
	items, err := List(dir)
	if err != nil || len(items) != 1 || items[0].Email != "a@x.com" {
		t.Fatalf("%v %+v", err, items)
	}
	raw, err := os.ReadFile(ipa + ".json")
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if strings.Contains(text, "password") || strings.Contains(text, "auth_code") {
		t.Fatal(text)
	}
}

func TestParseIPAName(t *testing.T) {
	b, v, ver := ParseIPAName("com.vk.vkclient_887160195_8.183.1.ipa")
	if b != "com.vk.vkclient" || v != "887160195" || ver != "8.183.1" {
		t.Fatalf("%s %s %s", b, v, ver)
	}
}

func TestListAndRemove(t *testing.T) {
	dir := t.TempDir()
	ipa := filepath.Join(dir, "com.vk.vkclient_887160195_8.183.1.ipa")
	if err := os.WriteFile(ipa, []byte("ipa"), 0o600); err != nil {
		t.Fatal(err)
	}
	WriteSidecar(ipa, Sidecar{AppID: 564177498, VersionID: "887160195", BundleID: "com.vk.vkclient", Name: "VK", Version: "8.183.1"})
	items, err := List(dir)
	if err != nil || len(items) != 1 {
		t.Fatalf("%v %+v", err, items)
	}
	if items[0].AppID != 564177498 || items[0].Name != "VK" {
		t.Fatalf("%+v", items[0])
	}
	other := filepath.Join(t.TempDir(), "x.ipa")
	if err := Remove(dir, other); err == nil {
		t.Fatal("must refuse path outside dir")
	}
	if err := Remove(dir, ipa); err != nil {
		t.Fatal(err)
	}
	items, _ = List(dir)
	if len(items) != 0 {
		t.Fatal(items)
	}
}

func TestDirSafeKeepsCyrillic(t *testing.T) {
	p := filepath.Join(t.TempDir(), "пакеты")
	if DirSafe(p) != p {
		t.Fatalf("DirSafe hid %s", p)
	}
}
