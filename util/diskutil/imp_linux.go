//go:build linux

package diskutil

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// RootFree reports available space on the root filesystem.
func RootFree() (Space, error) {
	var st unix.Statfs_t
	if err := unix.Statfs("/", &st); err != nil {
		return Space{}, fmt.Errorf("无法读取根目录可用容量: %w", err)
	}
	return Space{
		FreeBytes: uint64(st.Bavail) * uint64(st.Bsize),
		Checked:   true,
	}, nil
}
