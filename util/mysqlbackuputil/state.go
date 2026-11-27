package mysqlbackuputil

import (
	"strings"
	"sync"
	"time"
)

// JobState tracks the in-process backup/restore worker.
type JobState struct {
	mu        sync.Mutex
	busy      bool
	kind      string // full|incremental|restore
	message   string
	lastError string
	lastJob   string
	startedAt time.Time
}

var OnMessage func(string)

var globalState JobState

func State() *JobState {
	return &globalState
}

func (s *JobState) TryBegin(kind string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy {
		return false
	}
	s.busy = true
	s.kind = kind
	s.message = ""
	s.lastError = ""
	s.startedAt = time.Now()
	return true
}

func (s *JobState) Finish(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.busy = false
	s.lastJob = s.kind
	s.kind = ""
	s.startedAt = time.Time{}
	if err != nil {
		s.lastError = err.Error()
	}
}

// BusyDetails identifies the in-process job blocking another backup request.
func (s *JobState) BusyDetails() (kind string, startedAt time.Time, message string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.kind, s.startedAt, s.message
}

// LastErrorFor returns the most recent error for a job family. PostgreSQL and
// MySQL share the mutex, but their status pages must not display each other's
// failures.
func (s *JobState) LastErrorFor(prefix string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !strings.HasPrefix(s.lastJob, prefix) {
		return ""
	}
	return s.lastError
}

func (s *JobState) SetMessage(msg string) {
	s.mu.Lock()
	s.message = msg
	s.mu.Unlock()
	if OnMessage != nil {
		OnMessage(msg)
	}
}

func (s *JobState) Snapshot() (busy bool, kind, message, lastError string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.busy, s.kind, s.message, s.lastError
}

// SnapshotFor returns the current task and last error for one job family.
// The global state still serializes all database jobs, while each status page
// only observes tasks belonging to its own database.
func (s *JobState) SnapshotFor(prefix string) (busy bool, kind, message, lastError string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy && strings.HasPrefix(s.kind, prefix) {
		busy = true
		kind = strings.TrimPrefix(s.kind, prefix)
		message = s.message
	}
	if strings.HasPrefix(s.lastJob, prefix) {
		lastError = s.lastError
	}
	return busy, kind, message, lastError
}
