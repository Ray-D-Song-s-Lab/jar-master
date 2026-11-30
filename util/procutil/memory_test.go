package procutil

import (
	"os"
	"testing"
)

func TestSnapshotTreeAndSumUsage(t *testing.T) {
	snap, err := NewSnapshot()
	if err != nil {
		t.Fatalf("NewSnapshot failed: %v", err)
	}
	pid := int32(os.Getpid())
	tree := snap.TreeUsage(pid)
	if tree.MemoryBytes == 0 || tree.PIDCount < 1 {
		t.Fatalf("expected non-zero usage for current process %d: %+v", pid, tree)
	}
	sum := snap.SumUsage([]int32{pid, pid, -1, 0})
	if sum.MemoryBytes == 0 || sum.PIDCount != 1 {
		t.Fatalf("unexpected SumUsage=%+v (expected deduplicated PIDCount=1 and non-zero memory)", sum)
	}
	if snap.TreeRSS(0) != 0 || snap.TreeRSS(-5) != 0 {
		t.Fatal("expected zero RSS for non-positive PID")
	}
}
