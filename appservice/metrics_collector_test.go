package appservice

import (
	"path/filepath"
	"testing"
	"time"

	"jarmaster-go/db/servicemetric"
	"jarmaster-go/util/procutil"
)

func TestMetricsCollectorCPUDiffAndRestartReset(t *testing.T) {
	store, err := servicemetric.Open(filepath.Join(t.TempDir(), "metrics.db"))
	if err != nil {
		t.Fatalf("Open store failed: %v", err)
	}
	defer store.Close()

	cache := servicemetric.NewLiveCache()
	collector := NewMetricsCollector(store, cache, 4)
	t0 := time.Unix(1_700_000_000, 0)

	// Tick 1: baseline sample -> CPU 0%, Mem 256 MiB
	if err := collector.RecordTargets(t0, []ServiceTarget{
		{
			ServiceType: servicemetric.ServiceJar,
			ServiceID:   "p1",
			Running:     true,
			Usage:       procutil.ProcUsage{MemoryBytes: 256 << 20, CPUTimeSec: 10.0, PIDCount: 1},
		},
	}); err != nil {
		t.Fatalf("RecordTargets tick 1 failed: %v", err)
	}
	latest, _, ok := cache.Get(servicemetric.ServiceJar, "p1")
	if !ok || latest.CPUPercent != 0 || latest.MemBytes != 256<<20 {
		t.Fatalf("unexpected tick 1 latest: %+v ok=%v", latest, ok)
	}

	// Tick 2 (+10s): +10 CPU seconds across 4 cores = 25% global CPU
	if err := collector.RecordTargets(t0.Add(10*time.Second), []ServiceTarget{
		{
			ServiceType: servicemetric.ServiceJar,
			ServiceID:   "p1",
			Running:     true,
			Usage:       procutil.ProcUsage{MemoryBytes: 300 << 20, CPUTimeSec: 20.0, PIDCount: 1},
		},
	}); err != nil {
		t.Fatalf("RecordTargets tick 2 failed: %v", err)
	}
	latest, previews, ok := cache.Get(servicemetric.ServiceJar, "p1")
	if !ok || latest.CPUPercent != 25 || len(previews) != 2 {
		t.Fatalf("expected 25%% CPU and 2 previews, got %+v len=%d", latest, len(previews))
	}

	// Tick 3 (+20s): process restarted (CPUTimeSec < 20.0) -> resets cleanly to 0%
	if err := collector.RecordTargets(t0.Add(20*time.Second), []ServiceTarget{
		{
			ServiceType: servicemetric.ServiceJar,
			ServiceID:   "p1",
			Running:     true,
			Usage:       procutil.ProcUsage{MemoryBytes: 180 << 20, CPUTimeSec: 1.2, PIDCount: 1},
		},
	}); err != nil {
		t.Fatalf("RecordTargets tick 3 failed: %v", err)
	}
	latest, _, _ = cache.Get(servicemetric.ServiceJar, "p1")
	if latest.CPUPercent != 0 {
		t.Fatalf("expected CPU reset to 0 on restart, got %v", latest.CPUPercent)
	}

	// Tick 4 (+30s): stopped clears live latest while keeping stored history
	if err := collector.RecordTargets(t0.Add(30*time.Second), []ServiceTarget{
		{ServiceType: servicemetric.ServiceJar, ServiceID: "p1", Running: false},
	}); err != nil {
		t.Fatalf("RecordTargets tick 4 failed: %v", err)
	}
	if _, _, ok := cache.Get(servicemetric.ServiceJar, "p1"); ok {
		t.Fatal("expected latest cleared when stopped")
	}
	history, err := store.QueryHistory(servicemetric.ServiceJar, "p1", t0.Unix(), t0.Add(30*time.Second).Unix(), 100)
	if err != nil || len(history) != 3 {
		t.Fatalf("expected 3 persisted samples, got len=%d err=%v", len(history), err)
	}
}
