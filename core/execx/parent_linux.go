//go:build linux

package execx

import (
	"os/exec"
	"syscall"
)

func applyParentDeath(cmd *exec.Cmd) { cmd.SysProcAttr.Pdeathsig = syscall.SIGKILL }
