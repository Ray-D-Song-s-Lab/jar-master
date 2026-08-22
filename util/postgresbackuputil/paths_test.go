package postgresbackuputil

import (
	"path/filepath"
	"testing"
)

func TestBackupWALDirUsesSetScopedPathForRemote(t *testing.T) {
	backupDir := "/var/backups/pg"
	setID := "set-1"
	if got := BackupWALDir(backupDir, setID, true); got != filepath.Join(backupDir, "sets", setID, "wal") {
		t.Fatalf("remote wal dir = %q", got)
	}
	if got := BackupWALDir(backupDir, setID, false); got != filepath.Join(backupDir, "wal") {
		t.Fatalf("local wal dir = %q", got)
	}
}
