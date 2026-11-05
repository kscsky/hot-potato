package observability

import (
	"context"
	"log/slog"
	"time"

	"hotpotato/api/internal/store"
)

type Refresher struct {
	Store    *store.Store
	Metrics  *Metrics
	Interval time.Duration
}

func NewRefresher(st *store.Store, metrics *Metrics) *Refresher {
	return &Refresher{Store: st, Metrics: metrics, Interval: 5 * time.Second}
}

func (r *Refresher) Run(ctx context.Context, logger *slog.Logger) {
	r.refresh(ctx, logger)
	ticker := time.NewTicker(r.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.refresh(ctx, logger)
		}
	}
}

func (r *Refresher) refresh(ctx context.Context, logger *slog.Logger) {
	stats, err := r.Store.SystemStats(ctx, r.Store.Pool)
	if err != nil {
		if ctx.Err() == nil {
			logger.Warn("metrics stats refresh failed", "error", err)
		}
		return
	}
	counts, err := r.Store.RunStatusCounts(ctx, r.Store.Pool)
	if err != nil {
		if ctx.Err() == nil {
			logger.Warn("metrics run counts refresh failed", "error", err)
		}
		return
	}
	r.Metrics.ApplyStats(stats, counts)
}
