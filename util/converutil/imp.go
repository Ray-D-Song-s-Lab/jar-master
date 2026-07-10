package convertutil

import (
	"fmt"
	"jarmanage-go/util/logutil"
	"math"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// 默认空日期（1753-01-01），对应 Java 的 new Date(1753, 1, 1)
var defaultDate = time.Date(1753, time.January, 1, 0, 0, 0, 0, time.UTC)

// 可能的时间格式（用于日期解析）
var dateLayouts = []string{
	"2006-01-02 15:04:05", // yyyy-MM-dd HH:mm:ss
	"20060102 15:04:05",   // yyyyMMdd HH:mm:ss
	"2006/01/02 15:04:05", // yyyy/MM/dd HH:mm:ss
	"2006-01-02",          // yyyy-MM-dd
	"20060102",            // yyyyMMdd
	"2006/01/02",          // yyyy/MM/dd
}

// 用于匹配日期部分的正则表达式，对应 Java 代码中的 dateRegex
var dateRegexPatterns = []*regexp.Regexp{
	regexp.MustCompile(`^\d{4}-\d{1,2}-\d{1,2}$`), // yyyy-MM-dd
	regexp.MustCompile(`^\d{8}$`),                 // yyyyMMdd
	regexp.MustCompile(`^\d{4}/\d{1,2}/\d{1,2}$`), // yyyy/MM/dd
}

// Convert2String 将任意类型安全转换为字符串，类似 Java 的 convert2String
func Convert2String(obj interface{}) string {
	if IsNull(obj) {
		return ""
	}
	defer func() {
		if r := recover(); r != nil {
			// 发生异常时返回空字符串，模拟原 LogUtil.error
			logutil.Error("Convert2String panic: %v", r)
		}
	}()
	return fmt.Sprint(obj)
}

// Convert2Int 将任意类型转换为 int，对应 Java 的 convert2Int
// 若对象为 BigDecimal（Go 中使用 float64 近似表示），直接取整；
// 否则先转为字符串再解析，失败返回 0。
func Convert2Int(obj interface{}) int {
	if IsNull(obj) {
		return 0
	}
	// 模拟 Java 中 BigDecimal 的特殊处理：Go 中可以用 float64 代表 BigDecimal 值
	if f, ok := toFloat64(obj); ok {
		return int(f)
	}
	// 其他类型尝试转为字符串解析
	str := fmt.Sprint(obj)
	i, err := strconv.Atoi(str)
	if err != nil {
		logutil.Error("Convert2Int error: %v", err)
		return 0
	}
	return i
}

// Convert2DoubleWithScale 对 float64 值四舍五入保留 scale 位小数，对应 convert2Double(Double obj, int scale)
func Convert2DoubleWithScale(obj float64, scale int) float64 {
	if math.IsNaN(obj) || math.IsInf(obj, 0) {
		return 0.0
	}
	shift := math.Pow(10, float64(scale))
	return math.Round(obj*shift) / shift
}

// Convert2Double 将任意类型转换为 float64，对应 convert2Double(Object obj)
func Convert2Double(obj interface{}) float64 {
	if IsNull(obj) {
		return 0.0
	}
	// 尝试直接类型转换
	if f, ok := toFloat64(obj); ok {
		return f
	}
	// 尝试字符串解析
	str := fmt.Sprint(obj)
	f, err := strconv.ParseFloat(str, 64)
	if err != nil {
		logutil.Error("Convert2Double error: %v", err)
		return 0.0
	}
	return f
}

// Convert2Boolean 将任意类型转换为 bool，对应 convert2Boolean
func Convert2Boolean(obj interface{}) bool {
	if IsNull(obj) {
		return false
	}
	str := fmt.Sprint(obj)
	b, err := strconv.ParseBool(str)
	if err != nil {
		logutil.Error("Convert2Boolean error: %v", err)
		return false
	}
	return b
}

// Convert2Date 将任意类型转换为 time.Time，对应 convert2Date
// 支持格式：yyyy-MM-dd[ HH:mm:ss]、yyyyMMdd[ HH:mm:ss]、yyyy/MM/dd[ HH:mm:ss]
// 失败返回默认时间 1753-01-01
func Convert2Date(obj interface{}) time.Time {
	if IsNull(obj) {
		return defaultDate
	}
	str := fmt.Sprint(obj)
	// 若字符串只由字母和点号组成，视为无效
	if matched, _ := regexp.MatchString(`^[A-Za-z.]+$`, str); matched {
		return defaultDate
	}
	// 去除字母、空格、点号等后缀，保留日期时间部分（模拟 Java 中的 split 行为）
	parts := regexp.MustCompile(`[A-Za-z.]+`).Split(str, -1)
	if len(parts) == 0 {
		return defaultDate
	}
	cleaned := strings.TrimSpace(parts[0])
	// 提取日期部分（去除时间部分），用于匹配格式
	pre := strings.SplitN(cleaned, " ", 2)[0]
	pre = strings.TrimSpace(pre)

	var layout string
	switch {
	case dateRegexPatterns[0].MatchString(pre): // yyyy-MM-dd
		if strings.Contains(cleaned, " ") {
			layout = dateLayouts[0] // yyyy-MM-dd HH:mm:ss
		} else {
			layout = dateLayouts[3] // yyyy-MM-dd
		}
	case dateRegexPatterns[1].MatchString(pre): // yyyyMMdd
		if strings.Contains(cleaned, " ") {
			layout = dateLayouts[1] // yyyyMMdd HH:mm:ss
		} else {
			layout = dateLayouts[4] // yyyyMMdd
		}
	case dateRegexPatterns[2].MatchString(pre): // yyyy/MM/dd
		if strings.Contains(cleaned, " ") {
			layout = dateLayouts[2] // yyyy/MM/dd HH:mm:ss
		} else {
			layout = dateLayouts[5] // yyyy/MM/dd
		}
	default:
		return defaultDate
	}

	t, err := time.Parse(layout, cleaned)
	if err != nil {
		logutil.Error("Convert2Date error: %v", err)
		return defaultDate
	}
	return t
}

// IsNull 判断对象是否为 nil，对应 Java 的 isNull
func IsNull(obj interface{}) bool {
	if obj == nil {
		return true
	}
	// 检查接口底层值是否为 nil（处理带类型的 nil）
	v := reflect.ValueOf(obj)
	switch v.Kind() {
	case reflect.Ptr, reflect.Interface, reflect.Slice, reflect.Map, reflect.Chan, reflect.Func:
		return v.IsNil()
	}
	return false
}

// CopySameFields 将结构体 from 中与 to 同名字段（忽略大小写）的值复制到 to。
// 对应 Java 的 convertSameStructObj 泛型方法。
// 注意：from 和 to 必须为指向结构体的指针，否则无法设置值。
func CopySameFields(from interface{}, to interface{}) error {
	srcVal := reflect.ValueOf(from)
	dstVal := reflect.ValueOf(to)

	// 检查是否为指针
	if srcVal.Kind() != reflect.Ptr || dstVal.Kind() != reflect.Ptr {
		return fmt.Errorf("both from and to must be pointers to structs")
	}
	srcElem := srcVal.Elem()
	dstElem := dstVal.Elem()
	if srcElem.Kind() != reflect.Struct || dstElem.Kind() != reflect.Struct {
		return fmt.Errorf("both from and to must be pointers to structs")
	}

	srcType := srcElem.Type()
	dstType := dstElem.Type()

	for i := 0; i < srcType.NumField(); i++ {
		srcField := srcType.Field(i)
		srcValue := srcElem.Field(i)
		if !srcValue.CanInterface() {
			continue
		}
		// 查找目标中同名字段（忽略大小写）
		for j := 0; j < dstType.NumField(); j++ {
			dstField := dstType.Field(j)
			if strings.EqualFold(srcField.Name, dstField.Name) {
				dstValue := dstElem.Field(j)
				if dstValue.CanSet() && srcValue.Type().AssignableTo(dstValue.Type()) {
					dstValue.Set(srcValue)
				}
				break
			}
		}
	}
	return nil
}

// toFloat64 尝试将任意数值类型转换为 float64，模拟 BigDecimal 转数字处理
func toFloat64(v interface{}) (float64, bool) {
	switch val := v.(type) {
	case float64:
		return val, true
	case float32:
		return float64(val), true
	case int:
		return float64(val), true
	case int64:
		return float64(val), true
	default:
		return 0, false
	}
}
