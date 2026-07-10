package machineutil

import (
	"fmt"
	"net"
	"os"
	"runtime"
	"strings"

	"jarmanage-go/util/enviromentutil"

	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/disk"
	"github.com/shirou/gopsutil/v3/host"
	"github.com/shirou/gopsutil/v3/mem"
)

const GB = 1024 * 1024 * 1024

// MachineBaseInfo 对应Java的 MachineBaseInfo: machineName, machineIp, osArch, osName
type MachineBaseInfo struct {
	MachineName string `json:"machineName"`
	MachineIp   string `json:"machineIp"`
	OSArch      string `json:"osArch"`
	OSName      string `json:"osName"`
}

// MachineDiskInfo 对应Java的 MachineDiskInfo: dirName, total, free, used, useRatio
type MachineDiskInfo struct {
	DirName  string  `json:"dirName"`
	Total    float64 `json:"total"`
	Free     float64 `json:"free"`
	Used     float64 `json:"used"`
	UseRatio float64 `json:"useRatio"`
}

// GetMachineBaseInfo 获取机器基础信息，对应Java的 MachineUtil.getMachineBaseInfo()
func GetMachineBaseInfo() *MachineBaseInfo {
	return &MachineBaseInfo{
		MachineName: getHostName(),
		MachineIp:   getLocalIP(),
		OSArch:      runtime.GOARCH,
		OSName:      enviromentutil.GetDepolyPlatform(),
	}
}

// GetCPUNum 获取CPU核心数，对应Java的 MachineUtil.getCPUNum()
func GetCPUNum() int {
	cpuCount, _ := cpu.Counts(true)
	return cpuCount
}

// GetTotalMemory 获取总内存(GB)，对应Java的 MachineUtil.getTotalMemory()
func GetTotalMemory() float64 {
	vmem, _ := mem.VirtualMemory()
	if vmem != nil {
		return fmtRound(1.0*float64(vmem.Total)/GB, 2)
	}
	return 0
}

// GetMachineDiskInfo 获取磁盘分区信息列表，对应Java的 MachineUtil.getMachineDiskInfo()
func GetMachineDiskInfo() []MachineDiskInfo {
	result := make([]MachineDiskInfo, 0)
	partitions, _ := disk.Partitions(false)
	for _, p := range partitions {
		usage, _ := disk.Usage(p.Mountpoint)
		if usage != nil {
			totalGB := 1.0 * float64(usage.Total) / GB
			freeGB := 1.0 * float64(usage.Free) / GB
			usedGB := 1.0 * float64(usage.Used) / GB
			diskInfo := MachineDiskInfo{
				DirName:  p.Mountpoint,
				Total:    fmtRound(totalGB, 1),
				Free:     fmtRound(freeGB, 1),
				Used:     fmtRound(usedGB, 1),
				UseRatio: 0,
			}
			if totalGB != 0 {
				diskInfo.UseRatio = fmtRound(usedGB/totalGB*100, 2)
			}
			result = append(result, diskInfo)
		}
	}
	return result
}

// GetCPULoadRatio 获取CPU使用率(%)，对应Java的 MachineCPUInfo.loadRatio
func GetCPULoadRatio() float64 {
	cpuPercent, _ := cpu.Percent(1000000000, false) // 1 second
	if len(cpuPercent) > 0 {
		return fmtRound(cpuPercent[0], 2)
	}
	return 0
}

// GetMemoryUseRatio 获取内存使用率(%)，对应Java的 MachineMemoryInfo.useRatio
func GetMemoryUseRatio() float64 {
	vmem, _ := mem.VirtualMemory()
	if vmem != nil {
		return fmtRound(vmem.UsedPercent, 2)
	}
	return 0
}

// ========== 辅助函数 ==========

func getHostName() string {
	hostname, _ := os.Hostname()
	return hostname
}

func getLocalIP() string {
	addrs, _ := net.InterfaceAddrs()
	for _, addr := range addrs {
		if ipNet, ok := addr.(*net.IPNet); ok && !ipNet.IP.IsLoopback() && ipNet.IP.To4() != nil {
			return ipNet.IP.String()
		}
	}
	return "127.0.0.1"
}

func fmtRound(v float64, decimals int) float64 {
	format := fmt.Sprintf("%%.%df", decimals)
	str := fmt.Sprintf(format, v)
	var result float64
	fmt.Sscanf(str, "%f", &result)
	return result
}

var _ = host.Info
var _ = strings.TrimSpace
