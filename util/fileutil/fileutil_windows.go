//go:build windows
// +build windows

package fileutil

import (
	"jarmaster-go/util/logutil"
	"os"
	"syscall"
	"unsafe"
)

var (
	kernel32         = syscall.NewLazyDLL("kernel32.dll")
	procLockFileEx   = kernel32.NewProc("LockFileEx")
	procUnlockFileEx = kernel32.NewProc("UnlockFileEx")
)

const (
	LOCKFILE_EXCLUSIVE_LOCK   = 0x00000002
	LOCKFILE_FAIL_IMMEDIATELY = 0x00000001
)

// checkFileInUsePlatform 尝试对整个文件加独占锁（非阻塞）。若失败，则认为文件正在被使用。
func checkFileInUsePlatform(filePath string) bool {
	f, err := os.OpenFile(filePath, os.O_RDWR, 0)
	if err != nil {
		logutil.Error("CheckFileInUse open error: %v", err)
		return true
	}
	defer f.Close()

	handle := syscall.Handle(f.Fd())
	var overlapped syscall.Overlapped
	flags := uint32(LOCKFILE_EXCLUSIVE_LOCK | LOCKFILE_FAIL_IMMEDIATELY)

	ret, _, _ := syscall.Syscall6(
		procLockFileEx.Addr(),
		6,
		uintptr(handle),
		uintptr(flags),
		uintptr(0),
		uintptr(0xFFFFFFFF),
		uintptr(0xFFFFFFFF),
		uintptr(unsafe.Pointer(&overlapped)),
	)
	if ret == 0 {
		return true // 加锁失败，文件被占用
	}

	syscall.Syscall6(
		procUnlockFileEx.Addr(),
		5,
		uintptr(handle),
		uintptr(0),
		uintptr(0xFFFFFFFF),
		uintptr(0xFFFFFFFF),
		uintptr(unsafe.Pointer(&overlapped)),
		0,
	)
	return false
}
