package configutil

import (
	"encoding/json"
	"jarmaster-go/util/filelock"
	"os"
)

// Snapshot contains credentials. Persist it only in a protected task directory.
type Snapshot struct{ Default, Custom *AppConfig }

var snapshotPinned bool

func CaptureSnapshot() ([]byte, error) {
	mysql, pg := GetMySQLConfig(), GetPostgresConfig()
	mysql.Backup = GetMySQLBackupConfig()
	pg.Backup = GetPostgresBackupConfig()
	mu.RLock()
	defer mu.RUnlock()
	var custom AppConfig
	if customConfig != nil {
		custom = *customConfig
	}
	custom.MySQL = mysql
	custom.Postgres = pg
	return json.Marshal(Snapshot{Default: defaultConfig, Custom: &custom})
}

// UseSnapshot pins configuration for the worker's single executing task.
func UseSnapshot(data []byte) (func(), error) {
	var s Snapshot
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, err
	}
	if s.Custom != nil {
		s.Custom.MySQL.backupConfigured = true
		s.Custom.Postgres.backupConfigured = true
	}
	mu.Lock()
	oldDefault, oldCustom := defaultConfig, customConfig
	defaultConfig, customConfig = s.Default, s.Custom
	snapshotPinned = true
	mu.Unlock()
	return func() {
		mu.Lock()
		defaultConfig, customConfig = oldDefault, oldCustom
		snapshotPinned = false
		mu.Unlock()
	}, nil
}

// LockChanges keeps restore validation and its configuration snapshot consistent.
func LockChanges() (*os.File, error) { return filelock.Try(customConfigPath + ".lock") }
