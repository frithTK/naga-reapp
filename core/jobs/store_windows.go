//go:build windows

package jobs

import (
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"os/user"
)

func secureDirectory(path string) error {
	current, err := user.Current()
	if err != nil {
		return err
	}
	return exec.Command("icacls", path, "/inheritance:r", "/grant:r", current.Username+":(OI)(CI)F", "SYSTEM:(OI)(CI)F").Run()
}

func secureRootDirectory(root *os.Root) error { return secureDirectory(root.Name()) }
func syncRootDirectory(_ *os.Root) error      { return nil }
func lockJournal(file *os.File) error {
	return windows.LockFileEx(windows.Handle(file.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &windows.Overlapped{})
}
func replaceFile(from, to string) error {
	a, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	b, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(a, b, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}
func syncDirectory(path string) error { return nil } // MoveFileEx uses WRITE_THROUGH; the file itself was FlushFileBuffers'd by Sync.
