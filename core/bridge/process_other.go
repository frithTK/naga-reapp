//go:build !linux

package bridge

import "os/exec"

// Native process ownership on Windows is a separate acceptance gate. Do not
// launch an unowned experimental process until its Job Object implementation.
func prepareProcess(cmd *exec.Cmd) error {
	return &Error{"BRIDGE_PLATFORM_UNSUPPORTED", "bridge ещё не проверен на этой платформе"}
}

func killProcessTree(cmd *exec.Cmd) error { return nil }
