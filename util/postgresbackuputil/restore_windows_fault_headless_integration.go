//go:build windows && headless_integration

package postgresbackuputil

import (
	"fmt"
	"os"
	"strings"
)

// windowsRestoreStartFault provides deterministic, one-shot failure injection
// for the native Windows headless test. It is compiled only into the CI test
// binary and is never present in normal release builds.
func windowsRestoreStartFault(phase string) error {
	name := ""
	switch phase {
	case "new":
		name = "JARMASTER_HEADLESS_FAIL_RESTORE_NEW_START_ONCE"
	case "rollback":
		name = "JARMASTER_HEADLESS_FAIL_RESTORE_ROLLBACK_START_ONCE"
	default:
		return nil
	}
	marker := strings.TrimSpace(os.Getenv(name))
	if marker == "" {
		return nil
	}
	if err := os.Remove(marker); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("删除 Windows 恢复故障注入 marker 失败: %w", err)
	}
	return fmt.Errorf("headless integration injected PostgreSQL %s start failure", phase)
}
