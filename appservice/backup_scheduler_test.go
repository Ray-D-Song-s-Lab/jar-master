package appservice

import (
	"testing"
	"time"

	"jarmaster-go/db/postgresbackup"
)

func TestInitialFullRetryStateUsesSixExponentialRetries(t *testing.T) {
	location := time.FixedZone("test", 8*60*60)
	now := time.Date(2026, 8, 25, 10, 0, 0, 0, location)
	state := initialFullRetryState{}

	if !state.due(now) {
		t.Fatal("initial full backup should be due immediately")
	}
	state.failed(now, 2)

	for _, delay := range []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 16 * time.Minute, 32 * time.Minute} {
		if got := state.nextAttempt.Sub(now); got != delay {
			t.Fatalf("retry delay = %s, want %s", got, delay)
		}
		now = state.nextAttempt
		if !state.due(now) {
			t.Fatalf("retry should be due at %s", now)
		}
		state.failed(now, 2)
	}

	if !state.exhausted || state.retries != initialFullRetryLimit {
		t.Fatalf("retry state = %+v, want exhausted after %d retries", state, initialFullRetryLimit)
	}
	if state.due(now) {
		t.Fatal("exhausted retry state should not retry before the next full window")
	}
	if !state.due(state.nextWindow) {
		t.Fatal("retry state should reset at the next full window")
	}
}

func TestMissingActiveChainCanRetryFullRebuild(t *testing.T) {
	location := time.FixedZone("test", 8*60*60)
	now := time.Date(2026, 8, 25, 10, 0, 0, 0, location)
	retry := initialFullRetryState{}

	if !retry.due(now) {
		t.Fatal("missing active chain should trigger an immediate full rebuild")
	}
	retry.failed(now, 2)
	if retry.due(now) {
		t.Fatal("failed full rebuild should wait for the retry delay")
	}
	if retry.nextAttempt.Sub(now) != time.Minute {
		t.Fatalf("retry delay = %s, want 1m", retry.nextAttempt.Sub(now))
	}

	retry.reset()
	if !retry.due(now) {
		t.Fatal("successful full rebuild should reset the retry state")
	}
}

func TestPostgresWALSyncReadinessHonorsTargetType(t *testing.T) {
	if postgresWALSyncReady(time.Time{}, nil, false) {
		t.Fatal("initial PostgreSQL backup should not sync WAL without an active set")
	}
	if !postgresWALSyncReady(time.Now(), &postgresbackup.Set{ReplicationSlot: ""}, false) {
		t.Fatal("local PostgreSQL WAL sync should not require a replication slot")
	}
	if postgresWALSyncReady(time.Now(), &postgresbackup.Set{ReplicationSlot: ""}, true) {
		t.Fatal("remote PostgreSQL WAL sync should require a replication slot")
	}
	if !postgresWALSyncReady(time.Now(), &postgresbackup.Set{ReplicationSlot: "jarmaster_test"}, true) {
		t.Fatal("PostgreSQL WAL sync should proceed with a valid replication slot")
	}
}

func TestNormalizeBackupPageIndex(t *testing.T) {
	if got := normalizeBackupPageIndex(0); got != 1 {
		t.Fatalf("normalized zero page = %d, want 1", got)
	}
	if got := normalizeBackupPageIndex(-2); got != 1 {
		t.Fatalf("normalized negative page = %d, want 1", got)
	}
	if got := normalizeBackupPageIndex(3); got != 3 {
		t.Fatalf("normalized positive page = %d, want 3", got)
	}
}
