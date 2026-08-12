package machine

import (
	"github.com/gin-gonic/gin"
	"jarmaster-go/util/machineutil"
	"jarmaster-go/util/resultutil"
)

// DetailHandler 对应Java的 MachineDetailServlet
// 返回格式: { code:0, msg:"success", data:{ base:{...}, cpuNum:int, totalMemory:double, disk:[...] } }
func DetailHandler(c *gin.Context) {
	result := resultutil.OkResult()
	result.Add("base", machineutil.GetMachineBaseInfo())
	result.Add("cpuNum", machineutil.GetCPUNum())
	result.Add("totalMemory", machineutil.GetTotalMemory())
	result.Add("disk", machineutil.GetMachineDiskInfo())
	result.WriteJSON(c)
}

// RefreshHandler 对应Java的 MachineRefreshServlet
// 返回格式: { code:0, msg:"success", data:{ loadRatio:double, useRatio:double } }
func RefreshHandler(c *gin.Context) {
	result := resultutil.OkResult()
	result.Add("loadRatio", machineutil.GetCPULoadRatio())
	result.Add("useRatio", machineutil.GetMemoryUseRatio())
	result.WriteJSON(c)
}
