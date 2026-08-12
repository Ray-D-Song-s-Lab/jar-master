//go:build windows

package cmdutil

import "os/exec"

func setCommandProcessGroup(cmd *exec.Cmd) {}

func killProcessGroup(pid int) {}
