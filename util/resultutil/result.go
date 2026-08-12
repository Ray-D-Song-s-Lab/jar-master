package resultutil

import (
	"encoding/json"
	"jarmaster-go/util/logutil"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// Result 统一API响应结构体，对应Java的 com.code2roc.jarmaster.model.Result
type Result struct {
	Code int            `json:"code"`
	Msg  string         `json:"msg"`
	Data map[string]any `json:"data"`
}

// OkResult 创建成功响应 (code=0, msg="success")
func OkResult() *Result {
	return &Result{
		Code: 0,
		Msg:  "success",
		Data: make(map[string]any),
	}
}

// ErrorResult 创建失败响应 (code=-1, msg="fail")
func ErrorResult() *Result {
	return &Result{
		Code: -1,
		Msg:  "fail",
		Data: make(map[string]any),
	}
}

// ErrorResultWithMsg 创建自定义消息的失败响应
func ErrorResultWithMsg(msg string) *Result {
	return &Result{
		Code: -1,
		Msg:  msg,
		Data: make(map[string]any),
	}
}

// SetMsg 设置消息
func (r *Result) SetMsg(msg string) *Result {
	r.Msg = msg
	return r
}

// Add 向data中添加键值对（链式调用），对应Java的 Result.add(name, value)
func (r *Result) Add(key string, value any) *Result {
	r.Data[key] = value
	return r
}

// ToJSON 将Result序列化为JSON字符串
func (r *Result) ToJSON() string {
	bytes, err := json.Marshal(r)
	if err != nil {
		logutil.Error("Result.ToJSON error: %v", err)
		return `{"code":-1,"msg":"json marshal error","data":{}}`
	}
	return string(bytes)
}

// WriteJSON 将Result写入gin的ResponseWriter
func (r *Result) WriteJSON(c *gin.Context) {
	c.JSON(http.StatusOK, r)
}

// ========== 全局 PascalCase → camelCase 转换 ==========

// MarshalJSON 自定义JSON序列化，递归将data中所有key从PascalCase转为camelCase
// 这样DB实体struct无需逐个加json tag，统一在出口处转换，对齐Java的camelCase命名
func (r *Result) MarshalJSON() ([]byte, error) {
	converted := convertKeys(r.Data)
	return json.Marshal(map[string]any{
		"code": r.Code,
		"msg":  r.Msg,
		"data": converted,
	})
}

// convertKeys 递归转换数据中所有map的key为camelCase
func convertKeys(v any) any {
	switch val := v.(type) {
	case map[string]any:
		m := make(map[string]any, len(val))
		for k, v := range val {
			m[toCamel(k)] = convertKeys(v)
		}
		return m
	case []any:
		for i, item := range val {
			val[i] = convertKeys(item)
		}
		return val
	default:
		// 处理struct/指针等非map非slice类型：通过JSON往返将其转为map/slice
		// 再递归转换key。对于原始类型（string/number/bool）直接返回
		return convertNonMap(val)
	}
}

// convertNonMap 将struct/指针通过JSON往返转为map[string]any/[]any后递归转换
func convertNonMap(v any) any {
	bytes, err := json.Marshal(v)
	if err != nil {
		return v
	}
	var result any
	if err := json.Unmarshal(bytes, &result); err != nil {
		return v
	}
	// 只有map/slice才需要递归转换key，原始类型直接返回
	switch result.(type) {
	case map[string]any, []any:
		return convertKeys(result)
	default:
		return result
	}
}

// toCamel 将PascalCase字符串转为camelCase（小写首字母）
// "ProjectID" → "projectID", "ServiceName" → "serviceName"
// 注意：以连续大写缩写开头的字段（如 CPUNum, OSArch）仅小写首字母为 cpuNum→"cPUNum"，
// 这类极少数字段需要单独在struct上加 json tag 修正
func toCamel(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}
