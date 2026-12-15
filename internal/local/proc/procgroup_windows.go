//go:build windows

package proc

import (
	"os/exec"
	"syscall"
)

func processGroupAttr() *syscall.SysProcAttr { return &syscall.SysProcAttr{} }

func killGroup(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

func termGroup(cmd *exec.Cmd) { killGroup(cmd) }
