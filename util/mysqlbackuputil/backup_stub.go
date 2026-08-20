//go:build !linux && !windows

package mysqlbackuputil

import (
	"fmt"

	"jarmaster-go/util/dbutil"
)

func PlatformName() string {
	return "unsupported"
}

type BackupResult struct {
	Path                string
	SizeBytes           int64
	ToLSN               string
	BinlogFile          string
	BinlogPosition      string
	BinlogStartFile     string
	BinlogStartPosition string
	BinlogEndFile       string
	BinlogEndPosition   string
	ManifestPath        string
	Checksum            string
}

func RunBinlogHealthCheck(_ dbutil.Target, _ int64) error { return nil }

func RunFullBackup(target dbutil.Target, setRoot string, _compress bool, _throttleMBps int, logFn func(string)) (BackupResult, error) {
	return BackupResult{}, fmt.Errorf("当前平台不支持 MySQL 备份")
}

func RunIncrementalBackup(target dbutil.Target, setRoot, baseDir, runID string, _compress bool, _throttleMBps int, logFn func(string)) (BackupResult, error) {
	return BackupResult{}, fmt.Errorf("当前平台不支持 MySQL 备份")
}

func RestoreBackup(target dbutil.Target, setRoot, pointInTime string, stopService bool, _compressed bool, logFn func(string)) error {
	return fmt.Errorf("当前平台不支持 MySQL 恢复")
}
