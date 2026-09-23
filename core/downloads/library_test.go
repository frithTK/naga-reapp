package downloads

import (
	"os"
	"path/filepath"
	"testing"
)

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
