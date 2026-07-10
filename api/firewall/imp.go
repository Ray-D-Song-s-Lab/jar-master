package firewall

import (
	"jarmanage-go/db/firewallrule"
	"jarmanage-go/firewall"
	"jarmanage-go/util/converutil"
	"jarmanage-go/util/logutil"
	"jarmanage-go/util/resultutil"
	"jarmanage-go/util/stringutil"

	"github.com/gin-gonic/gin"
)

// ListHandler 防火墙规则列表 - POST /api/firewall/list
// 支持分页和按规则名称模糊搜索
func ListHandler(c *gin.Context) {
	result := resultutil.OkResult()
	paramMap := resultutil.GetParamMap(c)
	ruleName := convertutil.Convert2String(paramMap["ruleName"])
	pageIndex := convertutil.Convert2Int(paramMap["pageIndex"])
	pageSize := convertutil.Convert2Int(paramMap["pageSize"])
	if pageIndex <= 0 {
		pageIndex = 1
	}
	if pageSize <= 0 {
		pageSize = 10
	}
	sql := "1=1"
	if !stringutil.IsEmpty(ruleName) {
		sql += " and ruleName like '%" + ruleName + "%'"
	}
	entityList, err := firewallrule.SelectList(sql)
	if err != nil {
		logutil.Error("FirewallListHandler error: %v", err)
		resultutil.ErrorResultWithMsg("查询防火墙规则失败").WriteJSON(c)
		return
	}
	total := len(entityList)
	// 手动分页
	start := (pageIndex - 1) * pageSize
	if start > len(entityList) {
		start = len(entityList)
	}
	end := start + pageSize
	if end > len(entityList) {
		end = len(entityList)
	}
	pagedList := entityList[start:end]
	result.Add("total", total)
	result.Add("rows", pagedList)
	result.WriteJSON(c)
}

// InsertHandler 新增防火墙规则 - POST /api/firewall/insert
func InsertHandler(c *gin.Context) {
	entity := resultutil.BindJSON[firewallrule.FireWallRule](c)
	if entity == nil {
		resultutil.ErrorResultWithMsg("参数解析失败").WriteJSON(c)
		return
	}
	svc := firewall.NewFireWallService()
	if svc.AddRule(entity.RuleName, entity.RuleProtocol, entity.RulePort, entity.RuleAction) {
		firewallrule.Insert(entity)
		resultutil.OkResult().WriteJSON(c)
	} else {
		resultutil.ErrorResult().WriteJSON(c)
	}
}

// DeleteHandler 删除防火墙规则 - POST /api/firewall/delete
func DeleteHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	ruleID := convertutil.Convert2String(paramMap["ruleID"])
	if ruleID == "" {
		resultutil.ErrorResultWithMsg("参数 ruleID 不能为空").WriteJSON(c)
		return
	}
	ruleDO, err := firewallrule.SelectOne(ruleID)
	if err != nil || ruleDO == nil {
		resultutil.ErrorResultWithMsg("防火墙规则不存在").WriteJSON(c)
		return
	}
	svc := firewall.NewFireWallService()
	if svc.DeleteRule(ruleDO.RuleName, ruleDO.RuleProtocol, ruleDO.RulePort, ruleDO.RuleAction) {
		firewallrule.Delete(ruleID)
		resultutil.OkResult().WriteJSON(c)
	} else {
		resultutil.ErrorResult().WriteJSON(c)
	}
}
