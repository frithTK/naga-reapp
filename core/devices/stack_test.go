package devices

import (
	"os"
	"path/filepath"
	"testing"

	rerr "restore/core/errors"
)

func TestMuxProduct(t *testing.T) {
	if !muxProduct("12a8") || !muxProduct("129a") || !muxProduct("8600") {
		t.Fatal("iphone ids")
	}
	if muxProduct("1280") || muxProduct("12b0") || muxProduct("0000") {
		t.Fatal("other ids")
	}
}

func TestAppleUSBIn(t *testing.T) {
	dir := t.TempDir()
	if appleUSBIn(dir) {
		t.Fatal("empty")
	}
	phone := filepath.Join(dir, "3-1")
	if err := os.Mkdir(phone, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(phone, "idVendor"), []byte("05ac\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(phone, "idProduct"), []byte("12a8\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !appleUSBIn(dir) {
		t.Fatal("want phone")
	}
}

func TestMissingStack(t *testing.T) {
	if !isMissingStack(rerr.New(rerr.EnvMissingDeviceStack, "служба USB к iPhone не запущена")) {
		t.Fatal("stack")
	}
	if isMissingStack(rerr.New(rerr.DeviceNotFound, "телефон не подключён")) {
		t.Fatal("other")
	}
}
