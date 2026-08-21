//go:build !linux

package postgresbackuputil

import (
	"errors"
	"jarmaster-go/util/dbutil"
)

var unsupported = errors.New("PostgreSQL 原生物理备份仅支持 Linux amd64 chroot")

type BackupResult struct {
	Path             string
	SizeBytes        int64
	ManifestPath     string
	BackupStartLSN   string
	BackupEndLSN     string
	SystemIdentifier string
}

func PlatformName() string                   { return "unsupported" }
func CheckPrerequisites(dbutil.Target) error { return unsupported }
func RunFullBackup(dbutil.Target, string, string, []string, func(string)) (BackupResult, error) {
	return BackupResult{}, unsupported
}
func RunIncrementalBackup(dbutil.Target, string, string, string, string, []string, func(string)) (BackupResult, error) {
	return BackupResult{}, unsupported
}
func SyncWAL(dbutil.Target, string, func(string)) error { return unsupported }
func RestoreBackup(dbutil.Target, string, string, []string, []dbutil.PostgresTablespace, string, bool, func(string)) error {
	return unsupported
}
