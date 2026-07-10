package command

import (
	"jarmanage-go/api/common"
	"jarmanage-go/db/command"
	"jarmanage-go/util/cmdutil"
	"jarmanage-go/util/logutil"
	"jarmanage-go/util/resultutil"
	"strings"

	"github.com/gin-gonic/gin"
)

// ListHandler 命令列表 - POST /api/command/list
func ListHandler(c *gin.Context) {
	result := resultutil.OkResult()
	paramMap := resultutil.GetParamMap(c)
	projectID := common.GetString(paramMap, "projectID")
	sql := "1=1"
	if projectID != "" {
		sql += " and projectID = '" + projectID + "'"
	}
	entityList, err := command.SelectList(sql)
	if err != nil {
		logutil.Error("CommandListHandler error: %v", err)
		resultutil.ErrorResultWithMsg("查询命令列表失败").WriteJSON(c)
		return
	}
	result.Add("obj", entityList)
	result.WriteJSON(c)
}

// DetailHandler 命令详情 - POST /api/command/detail
func DetailHandler(c *gin.Context) {
	result := resultutil.OkResult()
	paramMap := resultutil.GetParamMap(c)
	commandID := common.GetString(paramMap, "commandID")
	if commandID == "" {
		resultutil.ErrorResultWithMsg("参数 commandID 不能为空").WriteJSON(c)
		return
	}
	entity, err := command.SelectOne(commandID)
	if err != nil || entity == nil {
		resultutil.ErrorResultWithMsg("命令不存在").WriteJSON(c)
		return
	}
	result.Add("obj", entity)
	result.WriteJSON(c)
}

// InsertHandler 新增命令 - POST /api/command/insert
func InsertHandler(c *gin.Context) {
	entity := resultutil.BindJSON[command.Command](c)
	if entity == nil {
		resultutil.ErrorResultWithMsg("参数解析失败").WriteJSON(c)
		return
	}
	command.Insert(entity)
	resultutil.OkResult().WriteJSON(c)
}

// UpdateHandler 更新命令 - POST /api/command/update
func UpdateHandler(c *gin.Context) {
	entity := resultutil.BindJSON[command.Command](c)
	if entity == nil {
		resultutil.ErrorResultWithMsg("参数解析失败").WriteJSON(c)
		return
	}
	command.Update(entity)
	resultutil.OkResult().WriteJSON(c)
}

// DeleteHandler 删除命令 - POST /api/command/delete
func DeleteHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	commandID := common.GetString(paramMap, "commandID")
	if commandID == "" {
		resultutil.ErrorResultWithMsg("参数 commandID 不能为空").WriteJSON(c)
		return
	}
	command.Delete(commandID)
	resultutil.OkResult().WriteJSON(c)
}

// ExecuteHandler 执行命令 - POST /api/command/execute
func ExecuteHandler(c *gin.Context) {
	result := resultutil.OkResult()
	paramMap := resultutil.GetParamMap(c)
	commandID := common.GetString(paramMap, "commandID")
	if commandID == "" {
		resultutil.ErrorResultWithMsg("参数 commandID 不能为空").WriteJSON(c)
		return
	}
	entity, err := command.SelectOne(commandID)
	if err != nil || entity == nil {
		resultutil.ErrorResultWithMsg("命令不存在").WriteJSON(c)
		return
	}
	executeResult := cmdutil.ExecuteCommandKeepLine(entity.CommandContent)
	// 将换行符替换为 </br>（与 Java 保持一致）
	executeResult = strings.ReplaceAll(executeResult, "\r\n", "</br>")
	executeResult = strings.ReplaceAll(executeResult, "\n", "</br>")
	result.Add("obj", executeResult)
	result.WriteJSON(c)
}
