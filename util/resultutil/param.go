package resultutil

import (
	"encoding/json"
	"io"
	"jarmanage-go/util/logutil"

	"github.com/gin-gonic/gin"
)

// GetParamMap 从POST请求body中解析JSON参数为map，对应Java的 CommonUtil.getParamMap(req)
func GetParamMap(c *gin.Context) map[string]any {
	paramMap := make(map[string]any)
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		logutil.Error("GetParamMap read body error: %v", err)
		return paramMap
	}
	if len(body) == 0 {
		return paramMap
	}
	if err := json.Unmarshal(body, &paramMap); err != nil {
		logutil.Error("GetParamMap unmarshal error: %v", err)
	}
	return paramMap
}

// BindJSON 从POST请求body中解析JSON参数到指定结构体，对应Java的 CommonUtil.getParamEntity(req, Class)
// 使用泛型实现，返回指针，解析失败返回nil
func BindJSON[T any](c *gin.Context) *T {
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		logutil.Error("BindJSON read body error: %v", err)
		return nil
	}
	if len(body) == 0 {
		return nil
	}
	var obj T
	if err := json.Unmarshal(body, &obj); err != nil {
		logutil.Error("BindJSON unmarshal error: %v", err)
		return nil
	}
	return &obj
}
