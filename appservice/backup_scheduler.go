package appservice

import "time"

const initialFullRetryLimit = 6

type initialFullRetryState struct {
	retries     int
	nextAttempt time.Time
	nextWindow  time.Time
	exhausted   bool
}

func (s *initialFullRetryState) reset() {
	*s = initialFullRetryState{}
}

func (s *initialFullRetryState) due(now time.Time) bool {
	if s.exhausted {
		if s.nextWindow.IsZero() || now.Before(s.nextWindow) {
			return false
		}
		s.reset()
	}
	return s.nextAttempt.IsZero() || !now.Before(s.nextAttempt)
}

func (s *initialFullRetryState) failed(now time.Time, fullAtHour int) {
	if s.retries >= initialFullRetryLimit {
		s.exhausted = true
		s.nextWindow = nextFullWindow(now, fullAtHour)
		return
	}
	delay := time.Minute * time.Duration(1<<s.retries)
	if delay > time.Hour {
		delay = time.Hour
	}
	s.retries++
	s.nextAttempt = now.Add(delay)
}

func nextFullWindow(now time.Time, fullAtHour int) time.Time {
	window := time.Date(now.Year(), now.Month(), now.Day(), fullAtHour, 0, 0, 0, now.Location())
	if !window.After(now) {
		window = window.Add(24 * time.Hour)
	}
	return window
}
