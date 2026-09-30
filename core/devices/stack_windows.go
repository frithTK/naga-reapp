//go:build windows

package devices

import (
	"context"
	"os/exec"
	"time"
)

func appleUSBPresent() bool {
	return true
}

func startUsbmuxd(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "sc.exe", "start", "Apple Mobile Device Service").Run()
}
