package downloads

import (
	"golang.org/x/sys/windows"
	"os"
)

var reopenInstallFile = windows.NewLazySystemDLL("kernel32.dll").NewProc("ReOpenFile")

// Reopen the already confined handle, denying writers and deletion until the
// caller releases it. This also pins the pathname used by Windows go-ios.
func OpenInstallFile(root *os.Root, name string) (*os.File, error) {
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	handle, _, callErr := reopenInstallFile.Call(file.Fd(), windows.GENERIC_READ, windows.FILE_SHARE_READ, 0)
	if handle == uintptr(windows.InvalidHandle) {
		return nil, callErr
	}
	return os.NewFile(handle, file.Name()), nil
}

func syncMetadata(_ *os.Root) error { return nil }

func sameSourceState(a, b os.FileInfo) bool {
	return os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}
