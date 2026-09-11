package appservice

import (
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestBackupDirSizeRefreshInterval(t *testing.T) {
	if backupDirSizeRefreshInterval != 15*time.Minute {
		t.Fatalf("refresh interval = %s, want 15m", backupDirSizeRefreshInterval)
	}
}

func TestBackupDirSizeCacheRefreshesInBackground(t *testing.T) {
	resetBackupDirSizeCacheForTest()
	previous := backupDirSizeScanner
	t.Cleanup(func() {
		backupDirSizeScanner = previous
		resetBackupDirSizeCacheForTest()
	})

	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	backupDirSizeScanner = func(string) (int64, error) {
		calls.Add(1)
		close(started)
		<-release
		return 123, nil
	}

	path := filepath.Join(t.TempDir(), "backups")
	requestBackupDirSizeRefresh(path)
	requestBackupDirSizeRefresh(path)
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("backup directory scan did not start")
	}
	if got := getBackupDirSizeStatus(path); got.Ready || !got.Refreshing || got.SizeBytes != 0 {
		t.Fatalf("initial status = %+v", got)
	}
	time.Sleep(10 * time.Millisecond)
	if calls.Load() != 1 {
		t.Fatalf("scan calls = %d, want one", calls.Load())
	}

	close(release)
	waitForBackupDirSize(t, path, func(status BackupDirSizeStatus) bool {
		return status.Ready && !status.Refreshing && status.SizeBytes == 123 && status.UpdatedAt != ""
	})
}

func TestBackupDirSizeCacheKeepsLastValueAfterFailure(t *testing.T) {
	resetBackupDirSizeCacheForTest()
	previous := backupDirSizeScanner
	t.Cleanup(func() {
		backupDirSizeScanner = previous
		resetBackupDirSizeCacheForTest()
	})

	var calls atomic.Int32
	backupDirSizeScanner = func(string) (int64, error) {
		if calls.Add(1) == 1 {
			return 456, nil
		}
		return 0, errors.New("scan failed")
	}

	path := filepath.Join(t.TempDir(), "backups")
	requestBackupDirSizeRefresh(path)
	waitForBackupDirSize(t, path, func(status BackupDirSizeStatus) bool {
		return status.Ready && !status.Refreshing && status.SizeBytes == 456
	})
	requestBackupDirSizeRefresh(path)
	waitForBackupDirSize(t, path, func(status BackupDirSizeStatus) bool {
		return !status.Refreshing && calls.Load() == 2
	})
	if got := getBackupDirSizeStatus(path); !got.Ready || got.SizeBytes != 456 || got.UpdatedAt == "" {
		t.Fatalf("status after failed refresh = %+v", got)
	}
}

func resetBackupDirSizeCacheForTest() {
	backupDirSizeCacheMu.Lock()
	backupDirSizeCache = make(map[string]backupDirSizeCacheEntry)
	backupDirSizeCacheMu.Unlock()
}

func waitForBackupDirSize(t *testing.T, path string, condition func(BackupDirSizeStatus) bool) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if condition(getBackupDirSizeStatus(path)) {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("backup directory status condition not met: %+v", getBackupDirSizeStatus(path))
}
