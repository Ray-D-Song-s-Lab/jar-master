package postgresbackuputil

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var walSegmentPattern = regexp.MustCompile(`^[0-9A-Fa-f]{24}$`)

// WALCutoffFromBackupLabel returns the exact WAL segment required to start a
// physical backup. Keeping this segment and newer files preserves recovery.
func WALCutoffFromBackupLabel(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "START WAL LOCATION:") {
			continue
		}
		start := strings.Index(line, "(file ")
		if start < 0 {
			break
		}
		value := strings.TrimSuffix(line[start+len("(file "):], ")")
		if walSegmentPattern.MatchString(value) {
			return strings.ToUpper(value), nil
		}
		break
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("backup_label 缺少有效的起始 WAL 文件: %s", path)
}

// PruneWALBefore removes only completed WAL segments older than cutoff. Timeline
// history files are retained because recovery can need them after promotion.
func PruneWALBefore(dir, cutoff string) error {
	if !walSegmentPattern.MatchString(cutoff) {
		return fmt.Errorf("无效的 WAL 清理边界: %s", cutoff)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	cutoff = strings.ToUpper(cutoff)
	for _, entry := range entries {
		name := entry.Name()
		if !walSegmentPattern.MatchString(name) || strings.ToUpper(name) >= cutoff {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	return nil
}
