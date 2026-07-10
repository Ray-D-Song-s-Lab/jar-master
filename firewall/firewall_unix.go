//go:build !windows

package firewall

import (
	"fmt"
	"jarmanage-go/util/cmdutil"
	"jarmanage-go/util/enviromentutil"
	"jarmanage-go/util/fileutil"
	"jarmanage-go/util/logutil"
	"os"
	"strings"
)

// ==================== firewalld 实现（对应 Java LinuxFireWallService） ====================

// LinuxFireWallService 基于 firewalld 的 Linux 防火墙服务实现（对应 Java LinuxFireWallService）
// 适用于 RHEL/CentOS/Fedora/OpenEuler/Kylin/UOS/Anolis 等使用 firewalld 的发行版
type LinuxFireWallService struct{}

// AddRule 通过 firewall-cmd 添加端口规则
func (s *LinuxFireWallService) AddRule(name, protocol, port, action string) bool {
	protocol = strings.ToLower(protocol)
	command := fmt.Sprintf("firewall-cmd --permanent --add-port=%s/%s", port, protocol)
	cmdutil.ExecuteLinuxCommand(command)

	command = "firewall-cmd --reload"
	cmdutil.ExecuteLinuxCommand(command)

	ruleList := s.getRuleList()
	for _, rule := range ruleList {
		if rule == port+"/"+protocol {
			return true
		}
	}
	return false
}

// DeleteRule 通过 firewall-cmd 删除端口规则
func (s *LinuxFireWallService) DeleteRule(name, protocol, port, action string) bool {
	protocol = strings.ToLower(protocol)
	command := fmt.Sprintf("firewall-cmd --permanent --remove-port=%s/%s", port, protocol)
	cmdutil.ExecuteLinuxCommand(command)

	command = "firewall-cmd --reload"
	cmdutil.ExecuteLinuxCommand(command)

	ruleList := s.getRuleList()
	for _, rule := range ruleList {
		if rule == port+"/"+protocol {
			return false
		}
	}
	return true
}

// getRuleList 获取当前 firewalld 已开放的端口列表
func (s *LinuxFireWallService) getRuleList() []string {
	command := "firewall-cmd --list-ports"
	result := cmdutil.ExecuteLinuxCommand(command)
	if result == "" {
		return nil
	}
	return strings.Fields(result)
}

// 确保 LinuxFireWallService 实现了 FireWallService 接口
var _ FireWallService = (*LinuxFireWallService)(nil)

// ==================== UFW 实现（对应 Java LinuxUFWService） ====================

// LinuxUFWService 基于 UFW 的 Linux 防火墙服务实现（对应 Java LinuxUFWService）
// 适用于 Ubuntu/Debian 等使用 UFW 的发行版
type LinuxUFWService struct{}

// AddRule 通过 ufw allow 添加端口规则
func (s *LinuxUFWService) AddRule(name, protocol, port, action string) bool {
	protocol = strings.ToLower(protocol)
	command := fmt.Sprintf("ufw allow %s/%s", port, protocol)
	cmdutil.ExecuteLinuxCommand(command)

	command = "ufw reload"
	cmdutil.ExecuteLinuxCommand(command)

	command = "ufw status"
	filePath := cmdutil.ExecuteLinuxCommandWithStore(command)
	defer os.Remove(filePath)

	result, err := fileutil.ReadFileWithEncoding(filePath, "UTF-8")
	if err != nil {
		logutil.Error("LinuxUFWService AddRule read status error: %v", err)
		return false
	}
	if strings.Contains(result, port+"/"+protocol) {
		return true
	}
	return false
}

// DeleteRule 通过 ufw delete allow 删除端口规则
func (s *LinuxUFWService) DeleteRule(name, protocol, port, action string) bool {
	protocol = strings.ToLower(protocol)
	command := fmt.Sprintf("ufw delete allow %s/%s", port, protocol)
	cmdutil.ExecuteLinuxCommand(command)

	command = "ufw reload"
	cmdutil.ExecuteLinuxCommand(command)

	command = "ufw status"
	filePath := cmdutil.ExecuteLinuxCommandWithStore(command)
	defer os.Remove(filePath)

	result, err := fileutil.ReadFileWithEncoding(filePath, "UTF-8")
	if err != nil {
		logutil.Error("LinuxUFWService DeleteRule read status error: %v", err)
		return false
	}
	if !strings.Contains(result, port+"/"+protocol) {
		return true
	}
	return false
}

// 确保 LinuxUFWService 实现了 FireWallService 接口
var _ FireWallService = (*LinuxUFWService)(nil)

// ==================== 工厂函数 ====================

// NewFireWallService 根据当前平台创建对应的防火墙服务实例（对应 Java FireWallServiceFactory）
// Windows -> WindowsFireWallService
// Ubuntu/Debian -> LinuxUFWService
// 其他 Linux -> LinuxFireWallService（firewalld）
func NewFireWallService() FireWallService {
	platform := enviromentutil.GetDepolyPlatform()
	if platform == enviromentutil.LinuxUbuntu || platform == enviromentutil.LinuxDebian {
		return &LinuxUFWService{}
	}
	return &LinuxFireWallService{}
}
