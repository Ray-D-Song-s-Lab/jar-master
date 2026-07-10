package serviceutil

import (
	"jarmanage-go/util/cmdutil"
	"jarmanage-go/util/enviromentutil"
	"strconv"
	"strings"
)

// ServiceInfo 系统服务信息
type ServiceInfo struct {
	ServiceName string `json:"serviceName"`
	Status      string `json:"serviceStatus"`
}

// 统一的服务状态常量，与 Java 版本 OSService.State 枚举对齐
const (
	StatusRunning = "RUNNING"
	StatusStopped = "STOPPED"
	StatusOther   = "OTHER"
)

// GetServiceList 获取系统服务列表
func GetServiceList(filterName string) []ServiceInfo {
	var services []ServiceInfo
	isWindows := enviromentutil.GetDepolyPlatform() == enviromentutil.Windows

	var output string
	if isWindows {
		output = cmdutil.ExecuteCommandKeepLine("sc query state= all")
		services = parseWindowsServices(output, filterName)
	} else {
		output = cmdutil.ExecuteCommandKeepLine("systemctl list-units --all --no-legend 2>/dev/null")
		services = parseLinuxServices(output, filterName)
	}

	return services
}

// StartService 启动系统服务
func StartService(serviceName string) error {
	isWindows := enviromentutil.GetDepolyPlatform() == enviromentutil.Windows
	if isWindows {
		_ = cmdutil.ExecuteCommandKeepLine("net start " + serviceName)
	} else {
		// 与 Java 版本保持一致：先 reset-failed 再 start
		_ = cmdutil.ExecuteCommandKeepLine("systemctl reset-failed")
		_ = cmdutil.ExecuteCommandKeepLine("systemctl start " + serviceName)
	}
	return nil
}

// StopService 停止系统服务
func StopService(serviceName string) error {
	isWindows := enviromentutil.GetDepolyPlatform() == enviromentutil.Windows
	if isWindows {
		_ = cmdutil.ExecuteCommandKeepLine("net stop " + serviceName)
	} else {
		// 与 Java 版本保持一致：先 reset-failed 再 stop
		_ = cmdutil.ExecuteCommandKeepLine("systemctl reset-failed")
		_ = cmdutil.ExecuteCommandKeepLine("systemctl stop " + serviceName)
	}
	return nil
}

// normalizeStatus 将原始平台状态字符串映射为统一的 RUNNING / STOPPED / OTHER
func normalizeStatus(rawStatus string) string {
	upper := strings.ToUpper(strings.TrimSpace(rawStatus))
	switch upper {
	case "RUNNING":
		return StatusRunning
	case "STOPPED":
		return StatusStopped
	default:
		// Windows: STOP_PENDING, START_PENDING, PAUSED, PAUSE_PENDING,
		//          CONTINUE_PENDING, UNKNOWN → OTHER
		// Linux:   exited, dead, failed, inactive → STOPPED
		//          其他中间态 → OTHER
		lower := strings.ToLower(strings.TrimSpace(rawStatus))
		switch lower {
		case "exited", "dead", "failed", "inactive":
			return StatusStopped
		default:
			return StatusOther
		}
	}
}

func parseLinuxServices(output, filterName string) []ServiceInfo {
	var services []ServiceInfo
	lines := strings.Split(output, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		unitName := fields[0]
		// 仅处理 .service 类型的单元，与 Java 版本保持一致
		if !strings.HasSuffix(unitName, ".service") {
			continue
		}
		// 去除 .service 后缀作为服务名
		serviceName := strings.TrimSuffix(unitName, ".service")
		rawStatus := fields[3] // systemctl list-units 输出第4列 SUB
		status := normalizeStatus(rawStatus)

		if filterName != "" && !strings.Contains(strings.ToLower(serviceName), strings.ToLower(filterName)) {
			continue
		}
		services = append(services, ServiceInfo{ServiceName: serviceName, Status: status})
	}
	return services
}

func parseWindowsServices(output, filterName string) []ServiceInfo {
	var services []ServiceInfo
	lines := strings.Split(output, "\n")
	var currentName string
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "SERVICE_NAME:") {
			currentName = strings.TrimSpace(strings.TrimPrefix(line, "SERVICE_NAME:"))
		}
		// sc query 输出格式: "        STATE              : 4  RUNNING"
		// Fields 拆分后: ["STATE", ":", "4", "RUNNING", ...]
		if strings.HasPrefix(line, "STATE") && currentName != "" {
			fields := strings.Fields(line)
			// 从末尾往前查找状态文本（跳过冒号、纯数字、括号内的描述）
			for i := len(fields) - 1; i >= 0; i-- {
				f := fields[i]
				if strings.HasPrefix(f, "(") || f == ":" {
					continue
				}
				if _, err := strconv.Atoi(f); err == nil {
					continue
				}
				// 找到状态文本（如 RUNNING / STOPPED / STOP_PENDING）
				rawStatus := f
				status := normalizeStatus(rawStatus)
				if filterName == "" || strings.Contains(strings.ToLower(currentName), strings.ToLower(filterName)) {
					services = append(services, ServiceInfo{ServiceName: currentName, Status: status})
				}
				break
			}
		}
	}
	return services
}

var _ = strings.TrimSpace
var _ = strconv.Atoi
