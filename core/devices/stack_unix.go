//go:build unix

package devices

import (
	"context"
	"os/exec"
	"time"
)

func appleUSBPresent() bool {
	return appleUSBIn("/sys/bus/usb/devices")
}

func startUsbmuxd(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "systemctl", "start", "usbmuxd").Run()
}
