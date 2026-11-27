//go:build linux

package mysqlbackuputil

import (
	"os/exec"
"jarmaster-go/util/taskexec"
)

func execLookPathImpl(name string) (string, error) {
	return exec.LookPath(name)
}

func execOutputImpl(name string, args []string) ([]byte, error) {
	return taskexec.Command(name, args...).Output()
}
