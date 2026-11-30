package common

import (
	"jarmaster-go/db/servicemetric"
	"jarmaster-go/depoly"
	"jarmaster-go/util/procutil"
)

// ResolveServiceMetrics reads cached live CPU/memory metrics and recent sparkline
// points for a Jar or War service, falling back to a direct process snapshot
// when the service is running before the first 10-second collector tick completes.
func ResolveServiceMetrics(
	serviceType string,
	serviceID string,
	serviceName string,
	status string,
	depolySvc depoly.DepolyService,
	getSnap func() *procutil.Snapshot,
) (float64, uint64, []servicemetric.Preview) {
	latest, previews, hasCached := servicemetric.DefaultCache().Get(serviceType, serviceID)
	if status != depoly.Running {
		return 0, 0, previews
	}
	if hasCached {
		return latest.CPUPercent, latest.MemBytes, previews
	}
	var snap *procutil.Snapshot
	if getSnap != nil {
		snap = getSnap()
	}
	usage := depolySvc.GetResourceUsage(serviceName, snap)
	return 0, usage.MemoryBytes, previews
}
