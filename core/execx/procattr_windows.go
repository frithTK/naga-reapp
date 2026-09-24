//go:build windows

package execx

import (
	"os/exec"
	"syscall"
)

func applySetpgid(cmd *exec.Cmd) {}

func applyNoWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000,
	}
}
