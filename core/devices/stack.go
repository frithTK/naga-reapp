package devices

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	rerr "restore/core/errors"
)

func isMissingStack(err error) bool {
	var e *rerr.E
	return errors.As(err, &e) && e.Code == rerr.EnvMissingDeviceStack
}

func appleUSBIn(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		base := filepath.Join(dir, entry.Name())
		vendor, err := os.ReadFile(filepath.Join(base, "idVendor"))
		if err != nil || !strings.EqualFold(strings.TrimSpace(string(vendor)), "05ac") {
			continue
		}
		product, err := os.ReadFile(filepath.Join(base, "idProduct"))
		if err != nil {
			continue
		}
		if muxProduct(string(product)) {
			return true
		}
	}
	return false
}

func muxProduct(id string) bool {
	id = strings.ToLower(strings.TrimSpace(id))
	if id == "8600" {
		return true
	}
	if len(id) != 4 || !strings.HasPrefix(id, "12") {
		return false
	}
	if id[2] != '9' && id[2] != 'a' {
		return false
	}
	switch id[3] {
	case '0', '1', '2', '3', '4', '5', '6', '7', '8', '9', 'a', 'b', 'c', 'd', 'e', 'f':
		return true
	default:
		return false
	}
}
