//go:build !linux && !windows

package downloads

import "os"

func OpenInstallFile(root *os.Root, name string) (*os.File, error) { return root.Open(name) }

func syncMetadata(_ *os.Root) error { return nil }

func sameSourceState(a, b os.FileInfo) bool {
	return os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}
