//go:build linux

package procutil

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// CgroupPIDs reads process IDs belonging to a systemd control group path.
func CgroupPIDs(controlGroup string) []int32 {
	if controlGroup == "" || !strings.HasPrefix(controlGroup, "/") {
		return nil
	}
	clean := filepath.Clean(controlGroup)
	if !strings.HasPrefix(clean, "/") || strings.Contains(clean, "..") {
		return nil
	}
	candidates := []string{
		filepath.Join("/sys/fs/cgroup", clean, "cgroup.procs"),
		filepath.Join("/sys/fs/cgroup/systemd", clean, "cgroup.procs"),
		filepath.Join("/sys/fs/cgroup/memory", clean, "cgroup.procs"),
	}
	for _, path := range candidates {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var pids []int32
		for _, line := range strings.Fields(string(data)) {
			if pid, err := strconv.ParseInt(line, 10, 32); err == nil && pid > 0 {
				pids = append(pids, int32(pid))
			}
		}
		if len(pids) > 0 {
			return pids
		}
	}
	return nil
}
