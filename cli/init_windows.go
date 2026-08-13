//go:build windows

package cli

import "golang.org/x/sys/windows"

// ShowAutoInitResult displays the outcome of a double-click initialization.
func ShowAutoInitResult(success bool, message string) {
	caption, icon := "JarMaster", uint32(windows.MB_ICONINFORMATION)
	if !success {
		caption = "JarMaster 初始化失败"
		icon = windows.MB_ICONERROR
	}
	text, err := windows.UTF16PtrFromString(message)
	if err != nil {
		return
	}
	title, err := windows.UTF16PtrFromString(caption)
	if err != nil {
		return
	}
	_, _ = windows.MessageBox(0, text, title, windows.MB_OK|icon)
}
