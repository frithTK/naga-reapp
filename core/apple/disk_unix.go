//go:build unix

package apple

import (
	"golang.org/x/sys/unix"

	rerr "restore/core/errors"
)

func ensureFreeSpace(dir string, need int64) error {
	var st unix.Statfs_t
	if err := unix.Statfs(dir, &st); err != nil {
		return nil
	}
	free := int64(st.Bavail) * int64(st.Bsize)
	if free < need {
		return rerr.New(rerr.DiskFull, "на диске меньше гигабайта свободного места").
			WithHint("освободите место и повторите")
	}
	return nil
}
