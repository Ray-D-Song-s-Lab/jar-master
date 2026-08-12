package commonutil

import (
	"jarmaster-go/util/configutil"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
)

// getNewGuid 返回当天精确到秒的时间戳 + 36 位 UUID 字符串
func GetNewGuid() string {
	dateStr := GetDateTagToSecond()
	randomStr := uuid.New().String() // UUID 字符串长度本身就是 36
	return dateStr + randomStr
}

// getDateTagToSecond 返回格式：yyyyMMddHHmmss
func GetDateTagToSecond() string {
	return time.Now().Format("20060102150405")
}

// getDateTagToSecond2 返回格式：yyyy-MM-dd@HH-mm-ss
func GetDateTagToSecond2() string {
	return time.Now().Format("2006-01-02@15-04-05")
}

// getDateFormatToSecond 返回格式：yyyy-MM-dd HH:mm:ss
func GetDateFormatToSecond() string {
	return time.Now().Format("2006-01-02 15:04:05")
}

// getDateFormatToDay 返回格式：yyyy-MM-dd
func GetDateFormatToDay() string {
	return time.Now().Format("2006-01-02")
}

// getRooptPath 根据 HTTP 请求构造根路径 URL
func GetRooptPath(r *http.Request) string {
	// 确定协议
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	// 优先使用 X-Forwarded-Proto 头（如果部署在反向代理后面）
	if proto := r.Header.Get("X-Forwarded-Proto"); proto != "" {
		scheme = proto
	}

	// 解析主机名和端口
	host := r.Host
	hostname, port, err := net.SplitHostPort(host)
	if err != nil {
		// Host 中不含端口，直接作为主机名
		hostname = host
		port = ""
	}

	// 如果端口为空，则根据协议设置默认端口
	if port == "" {
		if scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}

	// 若端口为 443，强制设置协议为 https（与 Java 逻辑一致）
	if port == "443" {
		scheme = "https"
	}

	// 获取上下文路径
	contextPath := configutil.GetConfigValue("contextpath")

	// 拼接 URL
	rootPageURL := scheme + "://" + hostname + ":" + port + contextPath
	if !strings.HasSuffix(rootPageURL, "/") {
		rootPageURL += "/"
	}
	return rootPageURL
}
