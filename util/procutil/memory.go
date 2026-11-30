package procutil

import (
	"github.com/shirou/gopsutil/v3/process"
)

// ProcUsage represents aggregated physical memory and cumulative CPU time
// across one or more OS processes.
type ProcUsage struct {
	MemoryBytes uint64
	CPUTimeSec  float64
	PIDCount    int
}

// Snapshot caches a point-in-time process table and parent-child tree so
// querying multiple services during a collection tick scans OS processes once.
type Snapshot struct {
	procs    map[int32]*process.Process
	children map[int32][]int32
}

// NewSnapshot collects the current OS process list and parent-child links.
func NewSnapshot() (*Snapshot, error) {
	list, err := process.Processes()
	if err != nil {
		return nil, err
	}
	snap := &Snapshot{
		procs:    make(map[int32]*process.Process, len(list)),
		children: make(map[int32][]int32, len(list)),
	}
	for _, proc := range list {
		snap.procs[proc.Pid] = proc
		ppid, err := proc.Ppid()
		if err == nil && ppid > 0 && ppid != proc.Pid {
			snap.children[ppid] = append(snap.children[ppid], proc.Pid)
		}
	}
	return snap, nil
}

// TreeUsage returns aggregated memory and cumulative CPU time for rootPID and
// all of its descendant processes.
func (s *Snapshot) TreeUsage(rootPID int32) ProcUsage {
	if rootPID <= 0 {
		return ProcUsage{}
	}
	if s == nil {
		return singleUsage(rootPID)
	}
	queue := []int32{rootPID}
	visited := map[int32]bool{rootPID: true}
	var total ProcUsage
	for len(queue) > 0 {
		pid := queue[0]
		queue = queue[1:]
		u := s.pidUsage(pid)
		total.MemoryBytes += u.MemoryBytes
		total.CPUTimeSec += u.CPUTimeSec
		total.PIDCount += u.PIDCount
		for _, child := range s.children[pid] {
			if !visited[child] {
				visited[child] = true
				queue = append(queue, child)
			}
		}
	}
	return total
}

// SumUsage returns aggregated memory and cumulative CPU time for a deduplicated
// set of PIDs.
func (s *Snapshot) SumUsage(pids []int32) ProcUsage {
	if len(pids) == 0 {
		return ProcUsage{}
	}
	seen := make(map[int32]bool, len(pids))
	var total ProcUsage
	for _, pid := range pids {
		if pid <= 0 || seen[pid] {
			continue
		}
		seen[pid] = true
		var u ProcUsage
		if s == nil {
			u = singleUsage(pid)
		} else {
			u = s.pidUsage(pid)
		}
		total.MemoryBytes += u.MemoryBytes
		total.CPUTimeSec += u.CPUTimeSec
		total.PIDCount += u.PIDCount
	}
	return total
}

// TreeRSS returns the combined RSS memory (in bytes) of rootPID and all of its
// descendant processes.
func (s *Snapshot) TreeRSS(rootPID int32) uint64 {
	return s.TreeUsage(rootPID).MemoryBytes
}

// SumRSS returns the combined RSS memory (in bytes) for a deduplicated set of PIDs.
func (s *Snapshot) SumRSS(pids []int32) uint64 {
	return s.SumUsage(pids).MemoryBytes
}

func (s *Snapshot) pidUsage(pid int32) ProcUsage {
	if proc := s.procs[pid]; proc != nil {
		return usageOf(proc)
	}
	return singleUsage(pid)
}

func singleUsage(pid int32) ProcUsage {
	proc, err := process.NewProcess(pid)
	if err != nil {
		return ProcUsage{}
	}
	return usageOf(proc)
}

func usageOf(proc *process.Process) ProcUsage {
	var out ProcUsage
	info, err := proc.MemoryInfo()
	if err != nil || info == nil {
		return out
	}
	out.MemoryBytes = info.RSS
	out.PIDCount = 1
	if times, err := proc.Times(); err == nil && times != nil {
		out.CPUTimeSec = times.User + times.System
	}
	return out
}
