//go:build unix && !linux

package execx

import "os/exec"

func applyParentDeath(cmd *exec.Cmd) {}
