package group

import (
	"github.com/gin-gonic/gin"
	"jarmanage-go/api/common"
	"jarmanage-go/db/group"
	"jarmanage-go/util/logutil"
	"jarmanage-go/util/resultutil"
)

// ListHandler 分组列表 - POST /api/group/list
func ListHandler(c *gin.Context) {
	result := resultutil.OkResult()
	entityList, err := group.SelectList("1=1")
	if err != nil {
		logutil.Error("GroupListHandler error: %v", err)
		resultutil.ErrorResultWithMsg("查询分组列表失败").WriteJSON(c)
		return
	}
	result.Add("obj", entityList)
	result.WriteJSON(c)
}

// DetailHandler 分组详情 - POST /api/group/detail
func DetailHandler(c *gin.Context) {
	result := resultutil.OkResult()
	paramMap := resultutil.GetParamMap(c)
	groupID := common.GetString(paramMap, "groupID")
	if groupID == "" {
		resultutil.ErrorResultWithMsg("参数 groupID 不能为空").WriteJSON(c)
		return
	}
	entity, err := group.SelectOne(groupID)
	if err != nil || entity == nil {
		resultutil.ErrorResultWithMsg("分组不存在").WriteJSON(c)
		return
	}
	result.Add("obj", entity)
	result.WriteJSON(c)
}

// InsertHandler 新增分组 - POST /api/group/insert
func InsertHandler(c *gin.Context) {
	entity := resultutil.BindJSON[group.Group](c)
	if entity == nil {
		resultutil.ErrorResultWithMsg("参数解析失败").WriteJSON(c)
		return
	}
	group.Insert(entity)
	resultutil.OkResult().WriteJSON(c)
}

// UpdateHandler 更新分组 - POST /api/group/update
func UpdateHandler(c *gin.Context) {
	entity := resultutil.BindJSON[group.Group](c)
	if entity == nil {
		resultutil.ErrorResultWithMsg("参数解析失败").WriteJSON(c)
		return
	}
	group.Update(*entity)
	resultutil.OkResult().WriteJSON(c)
}

// DeleteHandler 删除分组 - POST /api/group/delete
func DeleteHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	groupID := common.GetString(paramMap, "groupID")
	if groupID == "" {
		resultutil.ErrorResultWithMsg("参数 groupID 不能为空").WriteJSON(c)
		return
	}
	group.Delete(groupID)
	resultutil.OkResult().WriteJSON(c)
}
