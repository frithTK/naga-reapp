package downloads

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestInstallOwnershipMetadataCannotFallBackOnCorruption(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.ipa")
	if sc, err := ReadInstallSidecar(path); err != nil || sc.Email != "" {
		t.Fatal("local import rejected")
	}
	if err := os.WriteFile(path+".json", []byte("broken metadata"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadInstallSidecar(path); err == nil {
		t.Fatal("corrupt metadata treated as import")
	}
	if err := os.WriteFile(path+".json", []byte(`{"email":"synthetic@example.invalid"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if sc, err := ReadInstallSidecar(path); err != nil || sc.Email != "synthetic@example.invalid" {
		t.Fatal("ownership metadata lost")
	}
	if runtime.GOOS != "windows" {
		if err := os.Remove(path + ".json"); err != nil {
			t.Fatal(err)
		}
		outside := filepath.Join(t.TempDir(), "metadata.json")
		if err := os.WriteFile(outside, []byte(`{}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, path+".json"); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadInstallSidecar(path); err == nil {
			t.Fatal("symlink metadata accepted")
		}
	}
}

func TestIncompleteStoreMetadataCannotBecomeLocalImport(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.ipa")
	for _, data := range []string{`null`, `[]`, `{"app_id":9}`, `{"version_id":"8","email":"  "}`, `{"email":123}`} {
		if err := os.WriteFile(path+".json", []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadInstallSidecar(path); err == nil {
			t.Fatal("incomplete store metadata accepted")
		}
	}
	if err := WriteSidecar(path, Sidecar{Email: "  synthetic@example.invalid  "}); err != nil {
		t.Fatal(err)
	}
	if sc, err := ReadInstallSidecar(path); err != nil || sc.Email != "synthetic@example.invalid" {
		t.Fatal("owner normalization failed")
	}
}
