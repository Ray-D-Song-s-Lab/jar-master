package proxy

import (
	"jarmaster-go/db/proxy"
	"jarmaster-go/util/converutil"
	"jarmaster-go/util/logutil"
	"jarmaster-go/util/proxymanager"
	"jarmaster-go/util/resultutil"
	"jarmaster-go/util/stringutil"
	"net/http"

	"github.com/gin-gonic/gin"
)

// ListHandler 代理列表 - POST /api/proxy/list
func ListHandler(c *gin.Context) {
	result := resultutil.OkResult()
	paramMap := resultutil.GetParamMap(c)
	proxyName := convertutil.Convert2String(paramMap["proxyName"])
	pageIndex := convertutil.Convert2Int(paramMap["pageIndex"])
	pageSize := convertutil.Convert2Int(paramMap["pageSize"])
	if pageIndex <= 0 {
		pageIndex = 1
	}
	if pageSize <= 0 {
		pageSize = 10
	}
	sql := "1=1"
	if !stringutil.IsEmpty(proxyName) {
		sql += " and proxyName like '%" + proxyName + "%'"
	}
	entityList, err := proxy.SelectList(sql)
	if err != nil {
		logutil.Error("ProxyListHandler error: %v", err)
		resultutil.ErrorResultWithMsg("查询代理列表失败").WriteJSON(c)
		return
	}
	total := len(entityList)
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

func DetailHandler(c *gin.Context) {
	result := resultutil.OkResult()
	paramMap := resultutil.GetParamMap(c)
	proxyID := convertutil.Convert2String(paramMap["proxyID"])
	if proxyID == "" {
		resultutil.ErrorResultWithMsg("参数 proxyID 不能为空").WriteJSON(c)
		return
	}
	entity, err := proxy.SelectOne(proxyID)
	if err != nil || entity == nil {
		resultutil.ErrorResultWithMsg("代理不存在").WriteJSON(c)
		return
	}
	result.Add("obj", entity)
	result.WriteJSON(c)
}

func InsertHandler(c *gin.Context) {
	entity := resultutil.BindJSON[proxy.Proxy](c)
	if entity == nil {
		resultutil.ErrorResultWithMsg("参数解析失败").WriteJSON(c)
		return
	}
	proxy.Insert(entity)

	// ★ 热加载：新增代理规则立即生效
	proxymanager.OnInsert(*entity)

	resultutil.OkResult().WriteJSON(c)
}

func UpdateHandler(c *gin.Context) {
	entity := resultutil.BindJSON[proxy.Proxy](c)
	if entity == nil {
		resultutil.ErrorResultWithMsg("参数解析失败").WriteJSON(c)
		return
	}
	proxy.Update(*entity)

	// ★ 热加载：更新代理规则立即生效
	proxymanager.OnUpdate(*entity)

	resultutil.OkResult().WriteJSON(c)
}

func DeleteHandler(c *gin.Context) {
	paramMap := resultutil.GetParamMap(c)
	proxyID := convertutil.Convert2String(paramMap["proxyID"])
	if proxyID == "" {
		resultutil.ErrorResultWithMsg("参数 proxyID 不能为空").WriteJSON(c)
		return
	}
	proxy.Delete(proxyID)

	// ★ 热加载：删除代理规则立即生效
	proxymanager.OnDelete(proxyID)

	resultutil.OkResult().WriteJSON(c)
}

// ReverseProxyHandler 动态反向代理 - ANY /proxy/*proxyPath
// ★ 改造后：零DB查询 + 预建ReverseProxy（连接池复用）+ 内存匹配
func ReverseProxyHandler(c *gin.Context) {
	proxyPath := c.Param("proxyPath")

	pm := proxymanager.GetManager()
	matched := pm.MatchAndProxy(c.Writer, c.Request, proxyPath)

	if !matched {
		c.JSON(http.StatusNotFound, gin.H{"code": -1, "msg": "no proxy rule matched"})
	}
}
