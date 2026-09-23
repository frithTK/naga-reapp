//go:build windows

package apple

import (
	"golang.org/x/sys/windows"

	rerr "restore/core/errors"
)

func ensureFreeSpace(dir string, need int64) error {
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return nil
	}
	var free uint64
	if err := windows.GetDiskFreeSpaceEx(p, &free, nil, nil); err != nil {
		return nil
	}
	if int64(free) < need {
		return rerr.New(rerr.DiskFull, "на диске меньше гигабайта свободного места").
			WithHint("освободите место и повторите")
	}
	return nil
}
