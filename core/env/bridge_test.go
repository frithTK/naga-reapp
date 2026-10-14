package env_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"restore/core/env"
)

func TestBridgeResolutionDoesNotUsePATHOrFallbackFromOverride(t *testing.T) {
	root := t.TempDir()
	pathDir := t.TempDir()
	name := "naga-apple-bridge"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	write := func(path string) {
		t.Helper()
		if err := os.WriteFile(path, []byte("synthetic binary"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(pathDir, name))
	t.Setenv("PATH", pathDir)
	t.Setenv("NAGA_APPLE_BRIDGE", "")
	if got := env.FindAppleBridge(root, ""); got != "" {
		t.Fatal("resolved bridge from PATH")
	}
	bundled := filepath.Join(root, name)
	write(bundled)
	if got := env.FindAppleBridge(root, ""); got != bundled {
		t.Fatalf("bundle: %s", got)
	}
	if got := env.FindAppleBridge(root, filepath.Join(root, "missing")); got != "" {
		t.Fatal("bad override silently used bundle")
	}
	t.Setenv("NAGA_APPLE_BRIDGE", root)
	if got := env.FindAppleBridge(root, ""); got != "" {
		t.Fatal("directory accepted as executable")
	}
	explicit := filepath.Join(pathDir, name)
	t.Setenv("NAGA_APPLE_BRIDGE", explicit)
	if got := env.FindAppleBridge(root, ""); got != explicit {
		t.Fatal("environment override ignored")
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(explicit, 0o600); err != nil {
			t.Fatal(err)
		}
		if got := env.FindAppleBridge(root, ""); got != "" {
			t.Fatal("non-executable accepted")
		}
	}
}
