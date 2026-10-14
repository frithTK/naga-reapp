//go:build linux

package devices

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	rerr "restore/core/errors"
	"restore/core/rpc"
)

func TestInstallHookFailurePreventsGoIOSCommand(t *testing.T) {
	dir := t.TempDir()
	ipaPath := filepath.Join(dir, "test.ipa")
	file, err := os.Create(ipaPath)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(file)
	p, err := z.Create("Payload/Test.app/Info.plist")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Write([]byte(`<plist version="1.0"><dict><key>CFBundleIdentifier</key><string>com.naga.test</string></dict></plist>`)); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(dir, "called")
	bin := filepath.Join(dir, "ios")
	quoted := "'" + strings.ReplaceAll(marker, "'", "'\\''") + "'"
	script := "#!/bin/sh\ncase \"$1\" in\nlist) printf '%s\\n' '[{\"udid\":\"synthetic-device\",\"ProductVersion\":\"27.0\"}]' ;;\ninstall) echo install >> " + quoted + " ;;\napps) printf '%s\\n' '[]' ;;\nesac\n"
	if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	c := &Client{Bin: bin, Queue: rpc.NewSerial(0), IPADir: dir}
	want := rerr.New("INSTALL_JOURNAL_UNAVAILABLE", "не удалось сохранить состояние установки")
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, err = c.InstallWithHooks(ctx, "synthetic-device", ipaPath, "com.naga.test", &InstallHooks{BeforeCommand: func() error { return want }})
	if err != want {
		t.Fatalf("hook error was replaced: %v", err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("go-ios install ran after intent failure")
	}
}
