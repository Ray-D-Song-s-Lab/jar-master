//go:build linux

package diskutil

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// Free reports available space on the filesystem containing path.
func Free(path string) (Space, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return Space{}, fmt.Errorf("无法读取 %s 所在分区的可用容量: %w", path, err)
	}
	return Space{
		FreeBytes: uint64(st.Bavail) * uint64(st.Bsize),
		Checked:   true,
	}, nil
}
