package taskexec

import (
	"os/exec"
	"strconv"
)

func Kill(cmd *exec.Cmd) error {
	return exec.Command("taskkill.exe", "/PID", strconv.Itoa(cmd.Process.Pid), "/T", "/F").Run()
}
