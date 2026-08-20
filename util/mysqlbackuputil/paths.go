package mysqlbackuputil

import (
	"path/filepath"

	"jarmaster-go/util/commonutil"
)

func SetRoot(backupDir, setID string) string {
	return filepath.Join(backupDir, "sets", setID)
}

func FullDir(setRoot string) string {
	return filepath.Join(setRoot, "full")
}

func IncrementalDir(setRoot string, runID string) string {
	return filepath.Join(setRoot, "incremental", runID)
}

func BinlogDir(setRoot string) string {
	return filepath.Join(setRoot, "binlog")
}

func ManifestPath(setRoot string) string {
	return filepath.Join(setRoot, "manifest.json")
}

func BinlogStagingDir(setRoot string) string {
	return filepath.Join(setRoot, ".binlog-staging")
}

func NewSetID() string {
	return commonutil.GetDateTagToSecond2()
}

func DumpPath(setRoot string, compress bool) string {
	if compress {
		return filepath.Join(setRoot, "full", "dump.sql.gz")
	}
	return filepath.Join(setRoot, "full", "dump.sql")
}
