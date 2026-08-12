package device

import (
	"github.com/gin-gonic/gin"
	"jarmaster-go/api/common"
	"jarmaster-go/db/devicemanage"
	"jarmaster-go/util/resultutil"
)

// ListHandler 设备列表 - POST /api/device/list
func ListHandler(c *gin.Context) {
	result := resultutil.OkResult()
	entityList, err := devicemanage.SelectList("1=1")
	if err != nil {
		resultutil.ErrorResultWithMsg("查询设备列表失败").WriteJSON(c)
		return
	}
	result.Add("obj", entityList)
	result.WriteJSON(c)
}

// DetailHandler 设备详情 - POST /api/device/detail
func DetailHandler(c *gin.Context) {
	result := resultutil.OkResult()
	paramMap := resultutil.GetParamMap(c)
	deviceID := common.GetString(paramMap, "deviceID")
	if deviceID == "" {
		resultutil.ErrorResultWithMsg("参数 deviceID 不能为空").WriteJSON(c)
		return
	}
	entity, err := devicemanage.SelectOne(deviceID)
	if err != nil || entity == nil {
		resultutil.ErrorResultWithMsg("设备不存在").WriteJSON(c)
		return
	}
	result.Add("obj", entity)
	result.WriteJSON(c)
}

// InsertHandler 新增设备 - POST /api/device/insert
func InsertHandler(c *gin.Context) {
	entity := resultutil.BindJSON[devicemanage.DeviceManage](c)
	if entity == nil {
		resultutil.ErrorResultWithMsg("参数解析失败").WriteJSON(c)
		return
	}
	devicemanage.Insert(entity)
	resultutil.OkResult().WriteJSON(c)
}

// UpdateHandler 更新设备 - POST /api/device/update
func UpdateHandler(c *gin.Context) {
	entity := resultutil.BindJSON[devicemanage.DeviceManage](c)
	if entity == nil {
		resultutil.ErrorResultWithMsg("参数解析失败").WriteJSON(c)
		return
	}
	devicemanage.Update(*entity)
	resultutil.OkResult().WriteJSON(c)
}

// DeleteHandler 删除设备 - POST /api/device/delete
func DeleteHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	deviceID := common.GetString(paramMap, "deviceID")
	if deviceID == "" {
		resultutil.ErrorResultWithMsg("参数 deviceID 不能为空").WriteJSON(c)
		return
	}
	devicemanage.Delete(deviceID)
	resultutil.OkResult().WriteJSON(c)
}

// CheckHeartHandler 心跳检测 - GET /sp/device/check
func CheckHeartHandler(c *gin.Context) {
	resultutil.OkResult().Add("obj", "HeartResponse").WriteJSON(c)
}
