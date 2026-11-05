package store

import (
	"context"
	"sync"
	"time"
)

const (
	MaintenanceLockKey   int64 = 0x48504D41 // HPMA
	OutboxCleanupLockKey int64 = 0x48504F43 // HPOC
)

// TryAdvisoryLock holds a session-level Postgres advisory lock on a dedicated
// connection. The boolean is false when another session already owns it.
func (s *Store) TryAdvisoryLock(ctx context.Context, key int64) (func(), bool, error) {
	conn, err := s.Pool.Acquire(ctx)
	if err != nil {
		return nil, false, err
	}
	var locked bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, key).Scan(&locked); err != nil {
		conn.Release()
		return nil, false, err
	}
	if !locked {
		conn.Release()
		return nil, false, nil
	}
	var once sync.Once
	release := func() {
		once.Do(func() {
			unlockCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			_, _ = conn.Exec(unlockCtx, `SELECT pg_advisory_unlock($1)`, key)
			conn.Release()
		})
	}
	return release, true, nil
}

func (s *Store) CleanupRateLimits(ctx context.Context, before time.Time) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM rate_limits WHERE window_start < $1`, before)
	return err
}
