//go:build windows

package apple

import (
	"errors"
	"os"
)

func pauseProcess(int) error {
	return errors.New("пауза загрузки на Windows недоступна")
}

func resumeProcess(int) error {
	return errors.New("пауза загрузки на Windows недоступна")
}

func termProcess(pid int) error {
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return p.Kill()
}

func killProcess(pid int) error {
	return termProcess(pid)
}
