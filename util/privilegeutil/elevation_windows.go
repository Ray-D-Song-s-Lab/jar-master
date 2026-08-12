//go:build windows

package privilegeutil

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	seeMaskNoCloseProcess = 0x00000040
	swShowNormal          = 1
)

type shellExecuteInfo struct {
	cbSize       uint32
	fMask        uint32
	hwnd         windows.Handle
	lpVerb       *uint16
	lpFile       *uint16
	lpParameters *uint16
	lpDirectory  *uint16
	nShow        int32
	hInstApp     windows.Handle
	lpIDList     unsafe.Pointer
	lpClass      *uint16
	hkeyClass    windows.Handle
	dwHotKey     uint32
	hIcon        windows.Handle
	hProcess     windows.Handle
}

var shellExecuteEx = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")

// RelaunchElevatedForServiceCommand triggers the standard UAC prompt for a
// service-changing command, then waits for the elevated child to finish.
func RelaunchElevatedForServiceCommand(args []string) (bool, error) {
	if !NeedsServicePrivilege(args) {
		return false, nil
	}
	token, err := windows.OpenCurrentProcessToken()
	if err != nil {
		return false, fmt.Errorf("无法检查 Windows 管理员权限: %w", err)
	}
	defer token.Close()
	if token.IsElevated() {
		return false, nil
	}

	exe, err := os.Executable()
	if err != nil {
		return false, fmt.Errorf("无法获取 JarMaster 可执行文件路径: %w", err)
	}
	verb, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return false, err
	}
	file, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return false, err
	}
	parameters, err := windows.UTF16PtrFromString(joinWindowsArgs(args))
	if err != nil {
		return false, err
	}
	dir, err := windows.UTF16PtrFromString(currentDirectory())
	if err != nil {
		return false, err
	}
	info := shellExecuteInfo{
		cbSize:       uint32(unsafe.Sizeof(shellExecuteInfo{})),
		fMask:        seeMaskNoCloseProcess,
		lpVerb:       verb,
		lpFile:       file,
		lpParameters: parameters,
		lpDirectory:  dir,
		nShow:        swShowNormal,
	}
	result, _, callErr := syscall.SyscallN(shellExecuteEx.Addr(), uintptr(unsafe.Pointer(&info)))
	if result == 0 {
		if callErr == syscall.Errno(0) {
			callErr = windows.ERROR_CANCELLED
		}
		return false, fmt.Errorf("需要 Windows 管理员权限；UAC 提权未完成: %w", callErr)
	}
	defer windows.CloseHandle(info.hProcess)
	status, err := windows.WaitForSingleObject(info.hProcess, windows.INFINITE)
	if err != nil {
		return false, fmt.Errorf("等待已提升权限的 JarMaster 进程失败: %w", err)
	}
	if status != windows.WAIT_OBJECT_0 {
		return false, fmt.Errorf("等待已提升权限的 JarMaster 进程返回异常状态: %d", status)
	}
	var exitCode uint32
	if err := windows.GetExitCodeProcess(info.hProcess, &exitCode); err != nil {
		return false, fmt.Errorf("无法获取已提升权限的 JarMaster 退出状态: %w", err)
	}
	if exitCode != 0 {
		return false, fmt.Errorf("已提升权限的 JarMaster 命令失败，退出码 %d", exitCode)
	}
	return true, nil
}

func currentDirectory() string {
	dir, err := os.Getwd()
	if err != nil {
		return ""
	}
	return dir
}

func joinWindowsArgs(args []string) string {
	quoted := make([]string, len(args))
	for i, arg := range args {
		quoted[i] = quoteWindowsArg(arg)
	}
	return strings.Join(quoted, " ")
}

func quoteWindowsArg(arg string) string {
	if arg != "" && !strings.ContainsAny(arg, " \t\n\v\"") {
		return arg
	}
	var b strings.Builder
	b.WriteByte('"')
	backslashes := 0
	for _, r := range arg {
		if r == '\\' {
			backslashes++
			continue
		}
		if r == '"' {
			b.WriteString(strings.Repeat("\\", backslashes*2+1))
			b.WriteRune(r)
			backslashes = 0
			continue
		}
		b.WriteString(strings.Repeat("\\", backslashes))
		b.WriteRune(r)
		backslashes = 0
	}
	b.WriteString(strings.Repeat("\\", backslashes*2))
	b.WriteByte('"')
	return b.String()
}
