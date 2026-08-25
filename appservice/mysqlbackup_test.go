package appservice

import (
	"testing"
	"time"

	"jarmaster-go/util/configutil"
)

func TestShouldRunIncrementalBackup(t *testing.T) {
	cfg := configutil.MySQLBackupConfig{
		Enabled:                    true,
		IncrementalIntervalMinutes: 5,
	}.WithDefaults()
	now := time.Date(2026, 8, 18, 10, 0, 0, 0, time.Local)
	last := now.Add(-6 * time.Minute)
	if !ShouldRunIncrementalBackup(now, cfg, last) {
		t.Fatal("expected incremental after 6 minutes with 5 minute interval")
	}
	last = now.Add(-2 * time.Minute)
	if ShouldRunIncrementalBackup(now, cfg, last) {
		t.Fatal("expected skip within interval")
	}
	if ShouldRunIncrementalBackup(now, cfg, time.Time{}) {
		t.Fatal("expected skip when no successful full backup exists yet")
	}
}

func TestShouldRunFullBackup(t *testing.T) {
	cfg := configutil.MySQLBackupConfig{
		Enabled:          true,
		FullIntervalDays: 7,
		FullAtHour:       2,
	}.WithDefaults()
	now := time.Date(2026, 8, 18, 2, 30, 0, 0, time.Local)
	last := now.Add(-8 * 24 * time.Hour)
	if !ShouldRunFullBackup(now, cfg, last) {
		t.Fatal("expected full backup at scheduled hour after interval")
	}
	now = time.Date(2026, 8, 18, 10, 0, 0, 0, time.Local)
	if ShouldRunFullBackup(now, cfg, last) {
		t.Fatal("expected skip outside full hour")
	}
	if !ShouldRunFullBackup(now, cfg, time.Time{}) {
		t.Fatal("expected an immediate full backup when no successful full exists")
	}
}

func TestMySQLBackupConfigValidate(t *testing.T) {
	cfg := configutil.MySQLBackupConfig{
		IncrementalIntervalMinutes: 4,
	}.WithDefaults()
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error for interval below 5")
	}
	cfg.IncrementalIntervalMinutes = 61
	if err := cfg.WithDefaults().Validate(); err == nil {
		t.Fatal("expected error for interval above 60")
	}
	cfg = configutil.MySQLBackupConfig{LinuxThrottleMBps: 15}.WithDefaults()
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error for a throttle that is not a multiple of 10")
	}
	cfg.LinuxThrottleMBps = 10
	if err := cfg.Validate(); err != nil {
		t.Fatalf("valid Linux throttle rejected: %v", err)
	}
	cfg.LinuxThrottleMBps = 0
	if err := cfg.Validate(); err != nil {
		t.Fatalf("unlimited Linux throttle rejected: %v", err)
	}
	cfg.LinuxThrottleMBps = -10
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected error for a negative Linux throttle")
	}
}
