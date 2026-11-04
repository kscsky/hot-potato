//go:build !windows

package process

import (
	"os/exec"
	"syscall"
)

func Configure(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func KillTree(pid int) {
	_ = syscall.Kill(-pid, syscall.SIGKILL)
}
