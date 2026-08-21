package mysqlbackuputil

import (
	"strings"
	"time"
)

func optionValue(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `"`, `\"`)
	value = strings.ReplaceAll(value, "\n", `\n`)
	return `"` + value + `"`
}

func mysqlbinlogStopDatetime(value string) string {
	if parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(value)); err == nil {
		return parsed.Format("2006-01-02 15:04:05")
	}
	return value
}
