package taskexec

import (
	"os/exec"
	"syscall"
)

func Kill(cmd *exec.Cmd) error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
