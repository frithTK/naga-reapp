package downloads

import (
	"golang.org/x/sys/unix"
	"os"
	"syscall"
)

func OpenInstallFile(root *os.Root, name string) (*os.File, error) {
	return root.OpenFile(name, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
}

func syncMetadata(root *os.Root) error {
	file, err := root.Open(".")
	if err != nil {
		return err
	}
	defer file.Close()
	return file.Sync()
}

func sameSourceState(a, b os.FileInfo) bool {
	if !os.SameFile(a, b) || a.Size() != b.Size() || !a.ModTime().Equal(b.ModTime()) {
		return false
	}
	first, ok := a.Sys().(*syscall.Stat_t)
	second, otherOK := b.Sys().(*syscall.Stat_t)
	return ok && otherOK && first.Ctim == second.Ctim
}
