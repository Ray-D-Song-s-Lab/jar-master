//go:build !linux && !windows

package postgresbackuputil

import (
	"errors"
	"jarmaster-go/util/dbutil"
)

var unsupported = errors.New("PostgreSQL 原生物理备份仅支持 Linux amd64 chroot")

func PlatformName() string                   { return "unsupported" }
func CheckPrerequisites(dbutil.Target) error { return unsupported }
func RunFullBackup(dbutil.Target, string, string, []string, func(string)) (BackupResult, error) {
	return BackupResult{}, unsupported
}
func RunIncrementalBackup(dbutil.Target, string, string, string, string, []string, func(string)) (BackupResult, error) {
	return BackupResult{}, unsupported
}
func ReplicationSlotName(setID string) string { return "jarmaster_" + setID }
func DropReplicationSlot(dbutil.Target, string, string, string, func(string)) error {
	return unsupported
}
func SyncRemoteWAL(dbutil.Target, string, string, string, func(string)) error { return unsupported }
func SyncWAL(dbutil.Target, string, func(string)) error                       { return unsupported }
func RestoreBackup(dbutil.Target, string, string, []string, []dbutil.PostgresTablespace, string, bool, func(string)) error {
	return unsupported
}
