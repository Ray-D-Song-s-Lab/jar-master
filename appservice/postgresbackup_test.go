package appservice

import (
	"testing"
	"time"

	"jarmaster-go/db/postgresbackup"
	"jarmaster-go/util/configutil"
)

func TestShouldRunPostgresFull(t *testing.T) {
	cfg := configutil.PostgresBackupConfig{Enabled: true, FullIntervalDays: 7, FullAtHour: 2}.WithDefaultsFor("/backup")
	now := time.Date(2026, 8, 21, 2, 5, 0, 0, time.Local)
	if !ShouldRunPostgresFull(now, cfg, now.Add(-8*24*time.Hour)) {
		t.Fatal("expected a scheduled PostgreSQL full backup")
	}
	if ShouldRunPostgresFull(now.Add(3*time.Hour), cfg, now.Add(-8*24*time.Hour)) {
		t.Fatal("full backup must only run at the configured hour")
	}
	if !ShouldRunPostgresFull(now.Add(3*time.Hour), cfg, time.Time{}) {
		t.Fatal("expected an immediate full backup when no successful full exists")
	}
}

func TestPostgresRestoreChainFollowsBaseRunIDs(t *testing.T) {
	runs := []postgresbackup.Run{
		{RunID: "full", Type: postgresbackup.RunTypeFull, Status: postgresbackup.RunStatusSuccess, Path: "/full"},
		{RunID: "inc-1", Type: postgresbackup.RunTypeIncremental, BaseRunID: "full", Status: postgresbackup.RunStatusSuccess, Path: "/inc-1"},
		{RunID: "inc-2", Type: postgresbackup.RunTypeIncremental, BaseRunID: "inc-1", Status: postgresbackup.RunStatusSuccess, Path: "/inc-2"},
	}
	chain, err := postgresRestoreChain(runs, "")
	if err != nil || len(chain) != 3 || chain[0].RunID != "full" || chain[2].RunID != "inc-2" {
		t.Fatalf("unexpected restore chain: %+v, %v", chain, err)
	}
	_, err = postgresRestoreChain([]postgresbackup.Run{{RunID: "inc", Type: postgresbackup.RunTypeIncremental, BaseRunID: "missing", Status: postgresbackup.RunStatusSuccess}}, "")
	if err == nil {
		t.Fatal("expected missing base run to reject restore")
	}
}

func TestPostgresRestoreChainSelectsLatestRunBeforePITRTarget(t *testing.T) {
	runs := []postgresbackup.Run{
		{RunID: "full", Type: postgresbackup.RunTypeFull, Status: postgresbackup.RunStatusSuccess, FinishedAt: "2026-11-09T06:08:30Z", Path: "/full"},
		{RunID: "inc-before-target", Type: postgresbackup.RunTypeIncremental, BaseRunID: "full", Status: postgresbackup.RunStatusSuccess, FinishedAt: "2026-11-09T06:08:32Z", Path: "/inc-before-target"},
		{RunID: "inc-after-target", Type: postgresbackup.RunTypeIncremental, BaseRunID: "inc-before-target", Status: postgresbackup.RunStatusSuccess, FinishedAt: "2026-11-09T06:15:45Z", Path: "/inc-after-target"},
	}

	chain, err := postgresRestoreChain(runs, "2026-11-09T06:08:32.316Z")
	if err != nil || len(chain) != 2 || chain[0].RunID != "full" || chain[1].RunID != "inc-before-target" {
		t.Fatalf("unexpected PITR restore chain: %+v, %v", chain, err)
	}

	_, err = postgresRestoreChain(runs, "2026-11-09T06:08:29Z")
	if err == nil {
		t.Fatal("expected a PITR target before the full backup to be rejected")
	}
}

func TestShouldRunPostgresIncrementalRequiresFull(t *testing.T) {
	cfg := configutil.PostgresBackupConfig{Enabled: true, IncrementalIntervalMinutes: 5}.WithDefaultsFor("/backup")
	now := time.Now()
	if ShouldRunPostgresIncremental(now, cfg, now.Add(-2*time.Minute)) {
		t.Fatal("incremental backup must not run before its interval")
	}
}
