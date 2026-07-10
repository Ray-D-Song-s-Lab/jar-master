package stringutil

import (
	"net/url"
	"strings"
)

func IsEmpty(str string) bool {
	return str == "" || str == "null"
}

// URLDecode 对字符串进行URL解码，对应Java的 URLDecoder.decode()
// 解码失败时返回原字符串
func URLDecode(str string) string {
	if IsEmpty(str) {
		return str
	}
	decoded, err := url.QueryUnescape(str)
	if err != nil {
		return str
	}
	return decoded
}

func ReplacePrefix(s, old, new string) string {
	if strings.HasPrefix(s, old) {
		return new + strings.TrimPrefix(s, old)
	}
	return s
}
