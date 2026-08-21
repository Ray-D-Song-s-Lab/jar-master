package postgresbackuputil

import (
	"path/filepath"
	"strings"

	"jarmaster-go/util/commonutil"
)

func SetRoot(backupDir, setID string) string { return filepath.Join(backupDir, "sets", setID) }
func FullDir(setRoot string) string          { return filepath.Join(setRoot, "full") }
func IncrementalDir(setRoot, runID string) string {
	return filepath.Join(setRoot, "incremental", runID)
}
func TablespaceDir(setRoot, oid, runID string) string {
	return filepath.Join(setRoot, "tablespaces", oid, runID)
}
func WALDir(backupDir string) string { return filepath.Join(backupDir, "wal") }

// RemoteWALDir stores WAL streamed from a remote PostgreSQL host inside the
// backup set. Local backups keep using the shared WALDir(backupDir) archive.
func RemoteWALDir(backupDir, setID string) string {
	return filepath.Join(SetRoot(backupDir, setID), "wal")
}

func BackupWALDir(backupDir, setID string, remote bool) string {
	if remote {
		return RemoteWALDir(backupDir, setID)
	}
	return WALDir(backupDir)
}
func MetadataDir(setRoot string) string    { return filepath.Join(setRoot, "metadata") }
func RestoreDir(setRoot, id string) string { return filepath.Join(setRoot, ".restore", id) }
func NewSetID() string                     { return commonutil.GetNewGuid() }

func IsWithin(root, path string) bool {
	root = filepath.Clean(root)
	path = filepath.Clean(path)
	if root == path {
		return true
	}
	return strings.HasPrefix(path, root+string(filepath.Separator))
}
