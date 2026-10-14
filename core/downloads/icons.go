package downloads

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"

	ipa "restore/core/package"
)

func IconCachePath(dir string, appID int64, bundleID string) string {
	if dir == "" {
		return ""
	}
	if appID > 0 {
		return filepath.Join(dir, strconv.FormatInt(appID, 10)+".png")
	}
	if bundleID == "" {
		return ""
	}
	digest := sha256.Sum256([]byte(bundleID))
	return filepath.Join(dir, fmt.Sprintf("bundle-%x.png", digest[:12]))
}

func CachedIcon(dest string) string {
	if dest == "" {
		return ""
	}
	file, err := os.Open(dest)
	if err != nil {
		return ""
	}
	raw, err := io.ReadAll(io.LimitReader(file, ipa.MaxIconBytes+1))
	file.Close()
	if err != nil {
		return ""
	}
	normal, err := ipa.NormalizeIcon(raw)
	if err != nil {
		return ""
	}
	if !bytes.Equal(raw, normal) {
		return StoreIcon(dest, normal)
	}
	return dest
}

func StoreIcon(dest string, raw []byte) string {
	if dest == "" {
		return ""
	}
	normal, err := ipa.NormalizeIcon(raw)
	if err != nil {
		return ""
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
		return ""
	}
	file, err := os.CreateTemp(filepath.Dir(dest), ".icon-*.png")
	if err != nil {
		return ""
	}
	tmp := file.Name()
	defer os.Remove(tmp)
	_, err = file.Write(normal)
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		return ""
	}
	if err := os.Rename(tmp, dest); err != nil {
		return ""
	}
	return dest
}

func ExtractIcon(ipaPath, dest string) string {
	if icon := CachedIcon(dest); icon != "" {
		return icon
	}
	raw, err := ipa.ReadIcon(ipaPath)
	if err != nil {
		return ""
	}
	return StoreIcon(dest, raw)
}
