package hub

import (
	"sync"
	"time"
)

// limiter allows n requests per minute from one address, so one student cannot flood the projector.
type limiter struct {
	mu   sync.Mutex
	n    int
	seen map[string][]time.Time
}

func newLimiter(n int) *limiter {
	return &limiter{n: n, seen: map[string][]time.Time{}}
}

func (l *limiter) allow(addr string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := time.Now().Add(-time.Minute)
	recent := l.seen[addr][:0]
	for _, t := range l.seen[addr] {
		if t.After(cutoff) {
			recent = append(recent, t)
		}
	}
	if len(recent) >= l.n {
		l.seen[addr] = recent
		return false
	}
	l.seen[addr] = append(recent, time.Now())
	return true
}
