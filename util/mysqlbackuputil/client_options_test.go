package mysqlbackuputil

import (
	"strings"
	"testing"
)

func TestOptionValueEscapesSecrets(t *testing.T) {
	value := optionValue("a'b\\c\nvalue")
	if !strings.Contains(value, "a'b") || !strings.Contains(value, "\\\\") || !strings.Contains(value, "\\n") {
		t.Fatalf("escaped option value = %q", value)
	}
}

func TestMysqlbinlogStopDatetimeAcceptsRFC3339(t *testing.T) {
	got := mysqlbinlogStopDatetime("2026-08-21T10:30:00+08:00")
	if got != "2026-08-21 10:30:00" {
		t.Fatalf("stop datetime = %q", got)
	}
}
