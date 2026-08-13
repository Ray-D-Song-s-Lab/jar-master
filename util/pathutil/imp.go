package pathutil

import (
	"fmt"
	"path/filepath"
	"unicode"
)

// cjkRanges covers the Unicode blocks that users perceive as "Chinese":
// CJK radicals through unified ideographs, compatibility ideographs, and the
// fullwidth forms that Chinese input methods produce for punctuation.
var cjkRanges = &unicode.RangeTable{
	R16: []unicode.Range16{
		{Lo: 0x2E80, Hi: 0x9FFF, Stride: 1},
		{Lo: 0xF900, Hi: 0xFAFF, Stride: 1},
		{Lo: 0xFE30, Hi: 0xFE4F, Stride: 1},
		{Lo: 0xFF00, Hi: 0xFFEF, Stride: 1},
	},
	R32: []unicode.Range32{
		{Lo: 0x20000, Hi: 0x2FA1F, Stride: 1},
	},
}

// ValidateInstallPath resolves path to an absolute location and rejects it if
// it contains characters that break the bundled components. Erlang/RabbitMQ
// and the MSYS build of Redis both mishandle non-ASCII and spaces in paths, so
// this is checked up front instead of failing deep inside a service start.
//
// The check runs against the resolved path, which also catches the case where
// the JarMaster working directory itself contains such characters.
func ValidateInstallPath(label, path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("%s安装路径无法解析: %w", label, err)
	}
	for _, r := range abs {
		switch {
		case unicode.Is(cjkRanges, r):
			return "", fmt.Errorf("%s安装路径不能包含中文：%s", label, abs)
		case r == ' ' || r == '\t':
			return "", fmt.Errorf("%s安装路径不能包含空格：%s", label, abs)
		case r < 0x20 || r == 0x7F:
			return "", fmt.Errorf("%s安装路径不能包含控制字符：%q", label, abs)
		case r > unicode.MaxASCII:
			return "", fmt.Errorf("%s安装路径只能包含 ASCII 字符：%s", label, abs)
		}
	}
	return abs, nil
}
