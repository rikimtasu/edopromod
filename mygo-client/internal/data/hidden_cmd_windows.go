//go:build windows

package data

import (
	"os/exec"
	"syscall"
)

const winCreateNoWindow = 0x08000000

// ConfigureHiddenCmd suppresses console window flashes when launching helper CLI processes on Windows.
func ConfigureHiddenCmd(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: winCreateNoWindow,
	}
}
