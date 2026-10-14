//go:build !linux

package devices

import "os"

// Windows snapshots are opened with sharing that denies writes and deletion.
func installFileCommand(_ *os.File, path string) (string, []*os.File) { return path, nil }
