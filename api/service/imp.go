package service

import (
	"jarmaster-go/api/common"
	"jarmaster-go/util/resultutil"
	"jarmaster-go/util/serviceutil"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// ListHandler 系统服务列表 - POST /api/service/list
func ListHandler(c *gin.Context) {
	result := resultutil.OkResult()
	paramMap := resultutil.GetParamMap(c)
	serviceName := common.GetString(paramMap, "serviceName")
	pageIndex, _ := strconv.Atoi(common.GetString(paramMap, "pageIndex"))
	pageSize, _ := strconv.Atoi(common.GetString(paramMap, "pageSize"))
	if pageIndex <= 0 {
		pageIndex = 1
	}
	if pageSize <= 0 {
		pageSize = 10
	}

	allServices := serviceutil.GetServiceList(serviceName)
	total := len(allServices)
	start := (pageIndex - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}

	result.Add("total", total)
	result.Add("rows", allServices[start:end])
	result.WriteJSON(c)
}

// StartHandler 启动系统服务 - POST /api/service/start
func StartHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	serviceName := common.GetString(paramMap, "serviceName")
	if serviceName == "" {
		resultutil.ErrorResultWithMsg("参数 serviceName 不能为空").WriteJSON(c)
		return
	}
	serviceutil.StartService(serviceName)
	resultutil.OkResult().WriteJSON(c)
}

// StopHandler 停止系统服务 - POST /api/service/stop
func StopHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	serviceName := common.GetString(paramMap, "serviceName")
	if serviceName == "" {
		resultutil.ErrorResultWithMsg("参数 serviceName 不能为空").WriteJSON(c)
		return
	}
	serviceutil.StopService(serviceName)
	resultutil.OkResult().WriteJSON(c)
}

var _ = strings.TrimSpace
