package downloads

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSameSizeSourceChangeWithRestoredTimestampIsRejected(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := root.WriteFile("fixture.ipa", []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	source, err := OpenInstallSource(root, "fixture.ipa")
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	if err := root.WriteFile("fixture.ipa", []byte("modified"), 0o600); err != nil {
		t.Fatal(err)
	}
	stamp := source.Info.ModTime()
	if err := os.Chtimes(filepath.Join(root.Name(), "fixture.ipa"), stamp, stamp); err != nil {
		t.Fatal(err)
	}
	if err := source.Verify(); err == nil {
		t.Fatal("source modification hidden by restored mtime")
	}
}

func TestSourceOwnerIsFrozenAcrossSidecarReplacement(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	path := filepath.Join(root.Name(), "fixture.ipa")
	if err := root.WriteFile("fixture.ipa", []byte("fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteSidecar(path, Sidecar{Email: "original@example.invalid"}); err != nil {
		t.Fatal(err)
	}
	source, err := OpenInstallSource(root, "fixture.ipa")
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	if err := WriteSidecar(path, Sidecar{Email: "replacement@example.invalid"}); err != nil {
		t.Fatal(err)
	}
	if source.Sidecar.Email != "original@example.invalid" || source.Verify() == nil {
		t.Fatal("metadata replacement changed captured owner")
	}
}
