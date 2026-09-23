//go:build unix

package apple

import "syscall"

func pauseProcess(pid int) error {
	return syscall.Kill(-pid, syscall.SIGSTOP)
}

func resumeProcess(pid int) error {
	return syscall.Kill(-pid, syscall.SIGCONT)
}

func termProcess(pid int) error {
	return syscall.Kill(-pid, syscall.SIGTERM)
}

func killProcess(pid int) error {
	return syscall.Kill(-pid, syscall.SIGKILL)
}
