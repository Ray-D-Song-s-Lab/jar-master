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
	trimmed := strings.TrimSpace(value)
	if parsed, err := time.Parse(time.RFC3339Nano, trimmed); err == nil {
		if parsed.Nanosecond() == 0 {
			return parsed.Format("2006-01-02 15:04:05") + ".999999"
		}
		return parsed.Format("2006-01-02 15:04:05.999999")
	}
	if _, err := time.Parse("2006-01-02 15:04:05", trimmed); err == nil {
		// mysqlbinlog treats stop-datetime as exclusive at the given instant, so
		// second-precision inputs must include the whole second to avoid dropping
		// events that share that timestamp.
		return trimmed + ".999999"
	}
	if _, err := time.Parse("2006-01-02 15:04:05.999999", trimmed); err == nil {
		return trimmed
	}
	return value
}
