package appservice

import (
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"jarmaster-go/appservice/nativeservice"
	dbproject "jarmaster-go/db/project"
	"jarmaster-go/db/servicemetric"
	dbwar "jarmaster-go/db/war"
	"jarmaster-go/depoly"
	"jarmaster-go/util/logutil"
	"jarmaster-go/util/procutil"
)

const (
	metricsCollectInterval = 10 * time.Second
	metricsPruneEveryTicks = 60 // 10 minutes
)

type ServiceTarget struct {
	ServiceType string
	ServiceID   string
	Running     bool
	Usage       procutil.ProcUsage
}

type prevCPU struct {
	cpuTimeSec float64
	at         time.Time
}

type MetricsCollector struct {
	store    *servicemetric.Store
	cache    *servicemetric.LiveCache
	cpuCount int
	mu       sync.Mutex
	prev     map[string]prevCPU
}

var collectorOnce sync.Once

// InitServiceMetricsCollector starts the background 10-second CPU and memory
// collector for Jar, War, and binary services.
func InitServiceMetricsCollector() {
	collectorOnce.Do(func() {
		store, err := servicemetric.Default()
		if err != nil {
			logutil.Error("InitServiceMetricsCollector store open failed: %v", err)
			return
		}
		cache := servicemetric.DefaultCache()
		since := time.Now().Add(-30 * time.Minute).Unix()
		if seeded, seedErr := store.QueryRecentPreviews(since, 24); seedErr == nil {
			cache.SeedPreviews(seeded)
		}
		collector := NewMetricsCollector(store, cache, runtime.NumCPU())
		go collector.runLoop()
	})
}

func NewMetricsCollector(store *servicemetric.Store, cache *servicemetric.LiveCache, cpuCount int) *MetricsCollector {
	if cpuCount < 1 {
		cpuCount = 1
	}
	return &MetricsCollector{
		store:    store,
		cache:    cache,
		cpuCount: cpuCount,
		prev:     make(map[string]prevCPU),
	}
}

func (c *MetricsCollector) runLoop() {
	c.collectOnce(time.Now())
	ticker := time.NewTicker(metricsCollectInterval)
	defer ticker.Stop()
	tick := 0
	for now := range ticker.C {
		tick++
		c.collectOnce(now)
		if tick%metricsPruneEveryTicks == 0 {
			cutoff := now.Add(-servicemetric.Retention).Unix()
			if err := c.store.PruneBefore(cutoff); err != nil {
				logutil.Error("prune service metrics failed: %v", err)
			}
		}
	}
}

func (c *MetricsCollector) collectOnce(now time.Time) {
	targets := collectRuntimeTargets()
	if err := c.RecordTargets(now, targets); err != nil {
		logutil.Error("record service metrics failed: %v", err)
	}
}

// RecordTargets computes CPU percentages against previous samples, updates the
// in-memory live cache, and persists running samples to SQLite.
func (c *MetricsCollector) RecordTargets(now time.Time, targets []ServiceTarget) error {
	ts := now.Unix()
	activePreviews := make(map[string]servicemetric.Preview, len(targets))
	samples := make([]servicemetric.Sample, 0, len(targets))

	c.mu.Lock()
	activeKeys := make(map[string]bool, len(targets))
	for _, target := range targets {
		k := servicemetric.Key(target.ServiceType, target.ServiceID)
		if !target.Running {
			delete(c.prev, k)
			continue
		}
		activeKeys[k] = true
		cpuPct := c.computeCPUPercentLocked(k, target.Usage.CPUTimeSec, now)
		preview := servicemetric.Preview{
			TS:         ts,
			CPUPercent: cpuPct,
			MemBytes:   target.Usage.MemoryBytes,
		}
		activePreviews[k] = preview
		samples = append(samples, servicemetric.Sample{
			ServiceType: target.ServiceType,
			ServiceID:   target.ServiceID,
			TS:          ts,
			CPUPercent:  cpuPct,
			MemBytes:    target.Usage.MemoryBytes,
		})
	}
	for k := range c.prev {
		if !activeKeys[k] {
			delete(c.prev, k)
		}
	}
	c.mu.Unlock()

	c.cache.Update(activePreviews)
	return c.store.InsertBatch(samples)
}

func (c *MetricsCollector) computeCPUPercentLocked(key string, currCPU float64, now time.Time) float64 {
	prev, ok := c.prev[key]
	c.prev[key] = prevCPU{cpuTimeSec: currCPU, at: now}
	if !ok || currCPU < prev.cpuTimeSec {
		return 0
	}
	elapsed := now.Sub(prev.at).Seconds()
	if elapsed <= 0.1 {
		return 0
	}
	pct := ((currCPU - prev.cpuTimeSec) / (elapsed * float64(c.cpuCount))) * 100
	if pct < 0 {
		pct = 0
	} else if pct > 100 {
		pct = 100
	}
	return math.Round(pct*100) / 100
}

func collectRuntimeTargets() []ServiceTarget {
	snap, _ := procutil.NewSnapshot()
	depolySvc := depoly.NewDepolyService()
	var targets []ServiceTarget

	if projects, err := dbproject.SelectList("1=1 and (DepolyType is null or DepolyType='')"); err == nil {
		for _, p := range projects {
			jarPath := filepath.Join(p.JarPackagePath, p.ServiceName+".jar")
			if _, statErr := os.Stat(jarPath); statErr != nil {
				continue
			}
			running := depolySvc.GetStatus(p.ServiceName) == depoly.Running
			var usage procutil.ProcUsage
			if running {
				usage = depolySvc.GetResourceUsage(p.ServiceName, snap)
			}
			targets = append(targets, ServiceTarget{
				ServiceType: servicemetric.ServiceJar,
				ServiceID:   p.ProjectID,
				Running:     running,
				Usage:       usage,
			})
		}
	}

	if wars, err := dbwar.SelectList("1=1 and DepolyType='war'"); err == nil {
		for _, w := range wars {
			warPath := filepath.Join(w.JarPackagePath, "webapps", w.ServiceName+".war")
			if _, statErr := os.Stat(warPath); statErr != nil {
				continue
			}
			running := depolySvc.GetStatus(w.ServiceName) == depoly.Running
			var usage procutil.ProcUsage
			if running {
				usage = depolySvc.GetResourceUsage(w.ServiceName, snap)
			}
			targets = append(targets, ServiceTarget{
				ServiceType: servicemetric.ServiceWar,
				ServiceID:   w.ProjectID,
				Running:     running,
				Usage:       usage,
			})
		}
	}

	if mgr, err := nativeservice.Default(); err == nil {
		for _, item := range mgr.CollectUsage(snap) {
			targets = append(targets, ServiceTarget{
				ServiceType: servicemetric.ServiceNative,
				ServiceID:   item.ID,
				Running:     item.Running,
				Usage:       item.Usage,
			})
		}
	}

	return targets
}
