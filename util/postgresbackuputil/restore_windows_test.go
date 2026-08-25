//go:build windows

package postgresbackuputil

import (
	"path/filepath"
	"testing"
)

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

func TestWindowsRollbackTablespaceLinkPathUsesFailedCluster(t *testing.T) {
	space := windowsRestoreTablespace{OID: "16388", Deployed: true}
	failedDataPath := `C:\Postgres\data.jarmaster-failed-123`
	got := windowsRollbackTablespaceLinkPath(failedDataPath, space)
	want := filepath.Join(failedDataPath, "pg_tblspc", space.OID)
	if got != want {
		t.Fatalf("rollback tablespace link = %q, want %q", got, want)
	}
	if got == filepath.Join(`C:\Postgres\data`, "pg_tblspc", space.OID) {
		t.Fatal("rollback selected the restored old cluster junction")
	}

	space.Deployed = false
	if got := windowsRollbackTablespaceLinkPath(failedDataPath, space); got != "" {
		t.Fatalf("undeployed tablespace link = %q, want empty", got)
	}
}
