package mysqlbackuputil

import (
	"sync"
)

// JobState tracks the in-process backup/restore worker.
type JobState struct {
	mu        sync.Mutex
	busy      bool
	kind      string // full|incremental|restore
	message   string
	lastError string
}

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
	return true
}

func (s *JobState) Finish(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.busy = false
	s.kind = ""
	if err != nil {
		s.lastError = err.Error()
	}
}

func (s *JobState) SetMessage(msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.message = msg
}

func (s *JobState) Snapshot() (busy bool, kind, message, lastError string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.busy, s.kind, s.message, s.lastError
}
