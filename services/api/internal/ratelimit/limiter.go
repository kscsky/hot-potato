package ratelimit

import (
	"sync"
	"time"
)

type entry struct {
	count int
	reset time.Time
}

// Limiter is a small fixed-window counter. Phase one runs a single API
// process, so an in-memory limiter is sufficient and intentionally simple.
type Limiter struct {
	mu          sync.Mutex
	limit       int
	window      time.Duration
	entries     map[string]*entry
	lastCleanup time.Time
}

func New(limit int, window time.Duration) *Limiter {
	return &Limiter{
		limit:       limit,
		window:      window,
		entries:     map[string]*entry{},
		lastCleanup: time.Now(),
	}
}

func (l *Limiter) Allow(key string) bool {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()

	l.cleanup(now)

	current, ok := l.entries[key]
	if !ok || now.After(current.reset) {
		l.entries[key] = &entry{count: 1, reset: now.Add(l.window)}
		return true
	}
	if current.count >= l.limit {
		return false
	}
	current.count++
	return true
}

func (l *Limiter) cleanup(now time.Time) {
	if now.Sub(l.lastCleanup) < l.window {
		return
	}
	for key, value := range l.entries {
		if now.After(value.reset) {
			delete(l.entries, key)
		}
	}
	l.lastCleanup = now
}
