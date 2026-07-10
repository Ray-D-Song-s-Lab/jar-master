//go:build !windows
// +build !windows

package fileutil

import (
	"jarmanage-go/util/logutil"
	"os"
	"syscall"
)

// checkFileInUsePlatform 通过尝试加排他锁（非阻塞）来判断文件是否被其他进程占用。
// 返回 true 表示文件正在被使用（无法获得锁）。
func checkFileInUsePlatform(filePath string) bool {
	f, err := os.OpenFile(filePath, os.O_RDWR, 0)
	if err != nil {
		logutil.Error("CheckFileInUse open error: %v", err)
		return true
	}
	defer f.Close()

	fd := int(f.Fd())
	err = syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB)
	if err != nil {
		return true
	}
	_ = syscall.Flock(fd, syscall.LOCK_UN)
	return false
}
