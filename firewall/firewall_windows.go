//go:build windows

package firewall

import (
	"fmt"
	"jarmaster-go/util/cmdutil"
	"strings"
)

// WindowsFireWallService Windows 防火墙服务实现（对应 Java WindowsFireWallService）
// 使用 netsh advfirewall 命令管理 Windows 防火墙规则
type WindowsFireWallService struct{}

// AddRule 添加 Windows 防火墙入站规则
func (s *WindowsFireWallService) AddRule(name, protocol, port, action string) bool {
	command := fmt.Sprintf("netsh advfirewall firewall add rule name=\"%s\" dir=in protocol=%s localport=%s action=%s", name, protocol, port, action)
	result := cmdutil.ExecuteWindowCommand(command)
	// 中文 Windows 返回"确定"，英文 Windows 返回"Ok."
	if strings.Contains(result, "确定") || strings.Contains(result, "Ok.") {
		return true
	}
	return false
}

// DeleteRule 删除 Windows 防火墙规则
func (s *WindowsFireWallService) DeleteRule(name, protocol, port, action string) bool {
	command := fmt.Sprintf("netsh advfirewall firewall delete rule name=\"%s\"", name)
	result := cmdutil.ExecuteWindowCommand(command)
	// 中文 Windows 返回"确定"，英文 Windows 返回"Ok."
	if strings.Contains(result, "确定") || strings.Contains(result, "Ok.") {
		return true
	}
	return false
}

// 确保 WindowsFireWallService 实现了 FireWallService 接口
var _ FireWallService = (*WindowsFireWallService)(nil)

// NewFireWallService 创建 Windows 防火墙服务实例（对应 Java FireWallServiceFactory）
func NewFireWallService() FireWallService {
	return &WindowsFireWallService{}
}
