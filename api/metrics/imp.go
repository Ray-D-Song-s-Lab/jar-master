package metrics

import (
	"time"

	"jarmaster-go/db/servicemetric"
	"jarmaster-go/util/resultutil"

	"github.com/gin-gonic/gin"
)

type historyRequest struct {
	ServiceType string `json:"serviceType"`
	ServiceID   string `json:"serviceId"`
	Range       string `json:"range"`
}

func resolveRangeDuration(value string) (time.Duration, bool) {
	switch value {
	case "", "1h":
		return time.Hour, true
	case "6h":
		return 6 * time.Hour, true
	case "24h":
		return 24 * time.Hour, true
	case "72h":
		return 72 * time.Hour, true
	default:
		return 0, false
	}
}

func validServiceType(value string) bool {
	return value == servicemetric.ServiceJar ||
		value == servicemetric.ServiceWar ||
		value == servicemetric.ServiceNative
}

// HistoryHandler 查询服务历史 CPU 与内存趋势 - POST /api/metrics/history
func HistoryHandler(c *gin.Context) {
	var req historyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		resultutil.ErrorResultWithMsg("请求参数格式错误").WriteJSON(c)
		return
	}
	if !validServiceType(req.ServiceType) || req.ServiceID == "" {
		resultutil.ErrorResultWithMsg("参数 serviceType 或 serviceId 无效").WriteJSON(c)
		return
	}
	window, ok := resolveRangeDuration(req.Range)
	if !ok {
		resultutil.ErrorResultWithMsg("不支持的时间范围").WriteJSON(c)
		return
	}

	store, err := servicemetric.Default()
	if err != nil {
		resultutil.ErrorResultWithMsg("读取监控指标库失败").WriteJSON(c)
		return
	}

	now := time.Now()
	points, err := store.QueryHistory(req.ServiceType, req.ServiceID, now.Add(-window).Unix(), now.Unix(), 180)
	if err != nil {
		resultutil.ErrorResultWithMsg("查询监控历史失败").WriteJSON(c)
		return
	}

	latest, _, hasLatest := servicemetric.DefaultCache().Get(req.ServiceType, req.ServiceID)
	res := resultutil.OkResult().Add("points", points)
	if hasLatest {
		res.Add("latest", latest)
	} else {
		res.Add("latest", nil)
	}
	res.WriteJSON(c)
}
