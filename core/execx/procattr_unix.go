//go:build unix

package execx

import (
	"os/exec"
	"syscall"
)

func applySetpgid(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}
