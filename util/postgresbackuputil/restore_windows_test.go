//go:build windows

package postgresbackuputil

import "testing"

func TestNormalizeWindowsRecoveryTarget(t *testing.T) {
	got, err := normalizeWindowsRecoveryTarget("2026-08-21T10:30:00+08:00")
	if err != nil {
		t.Fatal(err)
	}
	if got != "2026-08-21 02:30:00.000000+00" {
		t.Fatalf("normalized PITR target = %q", got)
	}
	if _, err := normalizeWindowsRecoveryTarget("not-a-time"); err == nil {
		t.Fatal("invalid PITR target succeeded")
	}
}

func TestWindowsWithinIsCaseInsensitiveAndContained(t *testing.T) {
	if !windowsWithin(`C:\Postgres\data`, `c:\postgres\data\PG_VERSION`) {
		t.Fatal("contained Windows path was rejected")
	}
	if windowsWithin(`C:\Postgres\data`, `C:\Postgres\database`) {
		t.Fatal("prefix-only Windows path was accepted")
	}
}
