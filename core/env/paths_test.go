package env_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"restore/core/env"
)

func TestHasNonASCII(t *testing.T) {
	if env.HasNonASCII("/home/frith/ipa/x.ipa") {
		t.Fatal("ascii path")
	}
	if !env.HasNonASCII("/home/frith/ipa/Приложение.ipa") {
		t.Fatal("cyrillic name")
	}
	if env.HasNonASCII("/home/frith/ipa/x.ipa") {
		t.Fatal("slash must not trip the check")
	}
}

func TestLatinCopyASCIIDest(t *testing.T) {
	srcDir := t.TempDir()
	src := filepath.Join(srcDir, "Приложение.ipa")
	if err := os.WriteFile(src, []byte("ipa"), 0o600); err != nil {
		t.Fatal(err)
	}
	ipaDir := t.TempDir()
	dst, cleanup, err := env.LatinCopy(src, ipaDir)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if env.HasNonASCII(dst) {
		t.Fatalf("dst still non-ascii: %s", dst)
	}
	b, err := os.ReadFile(dst)
	if err != nil || string(b) != "ipa" {
		t.Fatalf("copy %v %q", err, b)
	}
	cleanup()
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Fatal("cleanup left file")
	}
}

func TestPlaceIPADir(t *testing.T) {
	latin := t.TempDir()
	got := env.PlaceIPADir(latin)
	if got != filepath.Join(latin, "ipa") {
		t.Fatalf("latin %s", got)
	}
	cyr := filepath.Join(latin, "состояние")
	got = env.PlaceIPADir(cyr)
	want := fmt.Sprintf("/var/tmp/naga-restore-%d/ipa", os.Getuid())
	if got != want {
		t.Fatalf("cyr %s want %s", got, want)
	}
	win := env.FallbackIPADir("windows", "", 1)
	if win != filepath.Join(`C:\ProgramData`, "naga-restore", "ipa") {
		t.Fatalf("windows empty ProgramData: %s", win)
	}
	win = env.FallbackIPADir("windows", `D:\Data`, 1)
	if win != filepath.Join(`D:\Data`, "naga-restore", "ipa") {
		t.Fatalf("windows ProgramData: %s", win)
	}
}

func TestResolveLatinIPADirInsideState(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_STATE_HOME", xdg)
	p := env.Resolve("", "", "")
	want := filepath.Join(xdg, "naga-restore", "ipa")
	if p.IPADir != want {
		t.Fatalf("IPADir %s want %s", p.IPADir, want)
	}
	if p.IconsDir != filepath.Join(xdg, "naga-restore", "icons") {
		t.Fatalf("icons %s", p.IconsDir)
	}
}

func TestResolveCyrillicStateCopiesIPA(t *testing.T) {
	root := t.TempDir()
	xdg := filepath.Join(root, "состояние")
	t.Setenv("XDG_STATE_HOME", xdg)
	src := filepath.Join(xdg, "naga-restore", "ipa")
	if err := os.MkdirAll(src, 0o700); err != nil {
		t.Fatal(err)
	}
	name := "naga-test-copy.ipa"
	if err := os.WriteFile(filepath.Join(src, name), []byte("ipa"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, name+".json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	p := env.Resolve("", "", "")
	want := fmt.Sprintf("/var/tmp/naga-restore-%d/ipa", os.Getuid())
	if p.IPADir != want {
		t.Fatalf("IPADir %s want %s", p.IPADir, want)
	}
	st, err := os.Stat(p.IPADir)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o700 {
		t.Fatalf("mode %o", st.Mode().Perm())
	}
	copied := filepath.Join(p.IPADir, name)
	t.Cleanup(func() {
		_ = os.Remove(copied)
		_ = os.Remove(copied + ".json")
	})
	b, err := os.ReadFile(copied)
	if err != nil || string(b) != "ipa" {
		t.Fatalf("copied ipa %v %q", err, b)
	}
	if _, err := os.Stat(copied + ".json"); err != nil {
		t.Fatal(err)
	}
}

func TestResolveFindsToolExe(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_STATE_HOME", xdg)
	root := t.TempDir()
	bin := filepath.Join(root, "tools", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(bin, "ipatool.exe")
	ios := filepath.Join(bin, "ios.exe")
	if err := os.WriteFile(exe, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ios, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NAGA_ROOT", root)
	p := env.Resolve("", "", "")
	if p.Root != root {
		t.Fatalf("root %s", p.Root)
	}
	if p.Ipatool != exe || p.IOS != ios {
		t.Fatalf("tools %s %s", p.Ipatool, p.IOS)
	}

	plain := t.TempDir()
	bin = filepath.Join(plain, "tools", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "ipatool"), []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "ios"), []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NAGA_ROOT", plain)
	p = env.Resolve("", "", "")
	if p.Ipatool != filepath.Join(bin, "ipatool") || p.IOS != filepath.Join(bin, "ios") {
		t.Fatalf("plain tools %s %s", p.Ipatool, p.IOS)
	}
}
