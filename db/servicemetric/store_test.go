package servicemetric

import (
	"path/filepath"
	"testing"
)

func TestStoreInsertQueryAndPrune(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "metrics.db"))
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer store.Close()

	samples := []Sample{
		{ServiceType: ServiceJar, ServiceID: "p1", TS: 1000, CPUPercent: 1.5, MemBytes: 100 << 20},
		{ServiceType: ServiceJar, ServiceID: "p1", TS: 1010, CPUPercent: 3.5, MemBytes: 120 << 20},
		{ServiceType: ServiceJar, ServiceID: "p1", TS: 1020, CPUPercent: 5.5, MemBytes: 140 << 20},
		{ServiceType: ServiceNative, ServiceID: "n1", TS: 1020, CPUPercent: 0.8, MemBytes: 32 << 20},
	}
	if err := store.InsertBatch(samples); err != nil {
		t.Fatalf("InsertBatch failed: %v", err)
	}

	points, err := store.QueryHistory(ServiceJar, "p1", 1000, 1020, 180)
	if err != nil {
		t.Fatalf("QueryHistory failed: %v", err)
	}
	if len(points) != 3 {
		t.Fatalf("expected 3 raw points, got %d", len(points))
	}
	if points[2].CPUMax != 5.5 || points[2].MemMax != 140<<20 {
		t.Fatalf("unexpected last point: %+v", points[2])
	}

	// Test downsampling bucket aggregation when range >> maxPoints.
	var dense []Sample
	for i := int64(0); i < 100; i++ {
		dense = append(dense, Sample{
			ServiceType: ServiceWar,
			ServiceID:   "w1",
			TS:          2000 + i*10,
			CPUPercent:  float64(i % 10),
			MemBytes:    uint64(200+i) << 20,
		})
	}
	if err := store.InsertBatch(dense); err != nil {
		t.Fatalf("InsertBatch dense failed: %v", err)
	}
	bucketed, err := store.QueryHistory(ServiceWar, "w1", 2000, 2990, 20)
	if err != nil {
		t.Fatalf("QueryHistory bucketed failed: %v", err)
	}
	if len(bucketed) == 0 || len(bucketed) > 22 {
		t.Fatalf("expected <=22 bucketed points, got %d", len(bucketed))
	}

	if err := store.PruneBefore(1015); err != nil {
		t.Fatalf("PruneBefore failed: %v", err)
	}
	afterPrune, err := store.QueryHistory(ServiceJar, "p1", 1000, 1020, 180)
	if err != nil {
		t.Fatalf("QueryHistory after prune failed: %v", err)
	}
	if len(afterPrune) != 1 || afterPrune[0].TS != 1020 {
		t.Fatalf("expected only ts=1020 after prune, got %+v", afterPrune)
	}
}
