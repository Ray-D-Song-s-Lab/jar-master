// Package taskexec attaches backup tools to the lifetime of their worker.
package taskexec

import (
	"context"
	"os/exec"
)

var Context = context.Background()

func Command(name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(Context, name, args...)
	configure(cmd)
	return cmd
}
