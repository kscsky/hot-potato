package ratelimit

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Postgres struct {
	Pool   *pgxpool.Pool
	Prefix string
	Limit  int
	Window time.Duration
}

func NewPostgres(pool *pgxpool.Pool, prefix string, limit int, window time.Duration) *Postgres {
	return &Postgres{Pool: pool, Prefix: prefix, Limit: limit, Window: window}
}

func (l *Postgres) Allow(ctx context.Context, key string) (bool, error) {
	windowStart := time.Now().UTC().Truncate(l.Window)
	var count int
	err := l.Pool.QueryRow(ctx, `
		INSERT INTO rate_limits (key, window_start, count)
		VALUES ($1, $2, 1)
		ON CONFLICT (key, window_start) DO UPDATE
		SET count = rate_limits.count + 1
		RETURNING count
	`, l.Prefix+"|"+key, windowStart).Scan(&count)
	if err != nil {
		return false, err
	}
	return count <= l.Limit, nil
}
