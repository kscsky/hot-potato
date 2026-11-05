package ratelimit

import (
	"context"
	"sync"
	"time"
)

type Limiter interface {
	Allow(ctx context.Context, key string) (bool, error)
}

type entry struct {
	count int
	reset time.Time
}

type Memory struct {
	mu          sync.Mutex
	limit       int
	window      time.Duration
	entries     map[string]*entry
	lastCleanup time.Time
}

func New(limit int, window time.Duration) *Memory {
	return &Memory{
		limit:       limit,
		window:      window,
		entries:     map[string]*entry{},
		lastCleanup: time.Now(),
	}
}

func (l *Memory) Allow(_ context.Context, key string) (bool, error) {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()

	l.cleanup(now)

	current, ok := l.entries[key]
	if !ok || now.After(current.reset) {
		l.entries[key] = &entry{count: 1, reset: now.Add(l.window)}
		return true, nil
	}
	if current.count >= l.limit {
		return false, nil
	}
	current.count++
	return true, nil
}

func (l *Memory) cleanup(now time.Time) {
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
