//go:build windows

package execx

import "os/exec"

func applySetpgid(cmd *exec.Cmd) {}
