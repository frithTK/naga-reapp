// Read-only comparison for X0.06. Run/build this file from the pinned go-ios
// checkout (v1.3.2); it deliberately has no dependency in the production core.
package main

import (
	"encoding/json"
	"io"
	"log"
	"log/slog"
	"os"
	"regexp"

	"github.com/danielpaulus/go-ios/ios"
	"github.com/danielpaulus/go-ios/ios/afc"
	"github.com/danielpaulus/go-ios/ios/installationproxy"
)

func main() {
	log.SetOutput(io.Discard)
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	result := map[string]any{"probe_ok": false, "backend": "go-ios"}
	defer func() { _ = json.NewEncoder(os.Stdout).Encode(result) }()
	list, err := ios.ListDevices()
	if err != nil {
		result["error_code"] = "ENV_MISSING_DEVICE_STACK"
		return
	}
	var usb []ios.DeviceEntry
	for _, device := range list.DeviceList {
		if device.Properties.ConnectionType == "USB" {
			usb = append(usb, device)
		}
	}
	if len(usb) == 0 {
		result["error_code"] = "DEVICE_NOT_FOUND"
		return
	}
	if len(usb) > 1 {
		result["error_code"] = "DEVICE_SELECTION_REQUIRED"
		return
	}
	lockdown, err := ios.ConnectLockdownWithSession(usb[0])
	if err != nil {
		result["error_code"] = "DEVICE_CONNECTION_FAILED"
		return
	}
	defer lockdown.Close()
	version, err := lockdown.GetProductVersion()
	if err == nil && regexp.MustCompile(`^[0-9]+\.[0-9]+(\.[0-9]+)?$`).MatchString(version) {
		result["ios_version"] = version
	}
	files, err := afc.New(usb[0])
	if err != nil {
		result["error_code"] = "DEVICE_CONNECTION_FAILED"
		return
	}
	defer files.Close()
	proxy, err := installationproxy.New(usb[0])
	if err != nil {
		result["error_code"] = "DEVICE_CONNECTION_FAILED"
		return
	}
	defer proxy.Close()
	result["probe_ok"] = true
	result["transport"] = "usb"
	result["handshake"] = true
	result["afc"] = true
	result["installation_proxy"] = true
}
