package appservice

import (
	"path/filepath"
	"strings"
	"sync"
	"time"

	"jarmaster-go/util/configutil"
	"jarmaster-go/util/logutil"
	"jarmaster-go/util/mysqlbackuputil"
)

const backupDirSizeRefreshInterval = 15 * time.Minute

type backupDirSizeCacheEntry struct {
	sizeBytes  int64
	ready      bool
	refreshing bool
	updatedAt  time.Time
}

type BackupDirSizeStatus struct {
	SizeBytes  int64
	Ready      bool
	Refreshing bool
	UpdatedAt  string
}

var (
	backupDirSizeCacheMu sync.RWMutex
	backupDirSizeCache   = make(map[string]backupDirSizeCacheEntry)
	backupDirSizeScanner = mysqlbackuputil.DirSize
	backupDirSizeOnce    sync.Once
)

// InitBackupDirSizeScanner starts the initial asynchronous scan and the
// periodic refresh loop. The cache is intentionally process-local.
func InitBackupDirSizeScanner() {
	backupDirSizeOnce.Do(func() {
		scanConfiguredBackupDirs()
		go func() {
			ticker := time.NewTicker(backupDirSizeRefreshInterval)
			defer ticker.Stop()
			for range ticker.C {
				scanConfiguredBackupDirs()
			}
		}()
	})
}

func scanConfiguredBackupDirs() {
	paths := map[string]string{
		"mysql":    absoluteBackupDir(configutil.GetMySQLBackupConfig().BackupDir),
		"postgres": absoluteBackupDir(configutil.GetPostgresBackupConfig().BackupDir),
	}
	seen := make(map[string]struct{}, len(paths))
	for _, path := range paths {
		path = normalizeBackupDir(path)
		if path == "" {
			continue
		}
		if _, ok := seen[path]; ok {
			continue
		}
		seen[path] = struct{}{}
		requestBackupDirSizeRefresh(path)
	}
}

func requestBackupDirSizeRefresh(path string) {
	path = normalizeBackupDir(path)
	if path == "" {
		return
	}

	backupDirSizeCacheMu.Lock()
	entry := backupDirSizeCache[path]
	if entry.refreshing {
		backupDirSizeCacheMu.Unlock()
		return
	}
	entry.refreshing = true
	backupDirSizeCache[path] = entry
	backupDirSizeCacheMu.Unlock()

	go func() {
		size, err := backupDirSizeScanner(path)
		backupDirSizeCacheMu.Lock()
		entry := backupDirSizeCache[path]
		entry.refreshing = false
		if err == nil {
			entry.sizeBytes = size
			entry.ready = true
			entry.updatedAt = time.Now()
		}
		backupDirSizeCache[path] = entry
		backupDirSizeCacheMu.Unlock()
		if err != nil {
			logutil.Error("backup directory size scan failed for %s: %v", path, err)
		}
	}()
}

func getBackupDirSizeStatus(path string) BackupDirSizeStatus {
	path = normalizeBackupDir(path)
	backupDirSizeCacheMu.RLock()
	entry := backupDirSizeCache[path]
	backupDirSizeCacheMu.RUnlock()
	status := BackupDirSizeStatus{
		SizeBytes:  entry.sizeBytes,
		Ready:      entry.ready,
		Refreshing: entry.refreshing,
	}
	if !entry.updatedAt.IsZero() {
		status.UpdatedAt = entry.updatedAt.Format(time.RFC3339)
	}
	return status
}

func normalizeBackupDir(path string) string {
	if strings.TrimSpace(path) == "" {
		return ""
	}
	if abs, err := filepath.Abs(path); err == nil {
		return filepath.Clean(abs)
	}
	return filepath.Clean(path)
}
