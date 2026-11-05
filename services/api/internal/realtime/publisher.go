package realtime

import (
	"context"
	"log/slog"
	"time"

	"hotpotato/api/internal/store"
)

type Publisher struct {
	Store           *store.Store
	Hub             *Hub
	Logger          *slog.Logger
	Interval        time.Duration
	Retention       time.Duration
	CleanupInterval time.Duration
	Backend         string
	InstanceID      string
	cursor          int64
}

func NewPublisher(st *store.Store, hub *Hub, logger *slog.Logger) *Publisher {
	return &Publisher{
		Store:           st,
		Hub:             hub,
		Logger:          logger,
		Interval:        250 * time.Millisecond,
		Retention:       time.Hour,
		CleanupInterval: 10 * time.Minute,
	}
}

func (p *Publisher) Run(ctx context.Context) {
	if p.Backend == "postgres" {
		cursor, err := p.Store.LatestOutboxEventID(ctx)
		if err != nil {
			p.Logger.Error("outbox cursor init failed", "error", err)
		}
		p.cursor = cursor
	}
	p.publishBatch(ctx)

	publishTicker := time.NewTicker(p.Interval)
	defer publishTicker.Stop()
	cleanupTicker := time.NewTicker(p.CleanupInterval)
	defer cleanupTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-publishTicker.C:
			p.publishBatch(ctx)
		case <-cleanupTicker.C:
			p.cleanup(ctx)
		}
	}
}

func (p *Publisher) cleanup(ctx context.Context) {
	release, acquired, err := p.Store.TryAdvisoryLock(ctx, store.OutboxCleanupLockKey)
	if err != nil {
		p.Logger.Warn("cleanup lock failed", "error", err)
		return
	}
	if !acquired {
		return
	}
	defer release()
	cleanupCtx := context.WithoutCancel(ctx)
	if err := p.Store.CleanupOutbox(cleanupCtx, p.Retention); err != nil {
		p.Logger.Warn("outbox cleanup failed", "error", err)
	}
	if err := p.Store.CleanupIdempotency(cleanupCtx); err != nil {
		p.Logger.Warn("idempotency cleanup failed", "error", err)
	}
	if err := p.Store.CleanupRateLimits(cleanupCtx, time.Now().Add(-24*time.Hour)); err != nil {
		p.Logger.Warn("rate limit cleanup failed", "error", err)
	}
}

func (p *Publisher) publishBatch(ctx context.Context) {
	if p.Backend == "postgres" {
		p.publishGlobal(ctx)
		return
	}
	for ctx.Err() == nil {
		events, err := p.Store.UnpublishedEvents(ctx, 100)
		if err != nil {
			if ctx.Err() == nil {
				p.Logger.Error("outbox read failed", "error", err)
			}
			return
		}
		if len(events) == 0 {
			return
		}

		ids := make([]int64, 0, len(events))
		for _, event := range events {
			p.Hub.Publish(Event{
				ID:          event.ID,
				WorkspaceID: event.WorkspaceID,
				IssueID:     event.IssueID,
				UserID:      event.UserID,
				Type:        event.Type,
				Payload:     event.Payload,
				CreatedAt:   event.CreatedAt,
			})
			ids = append(ids, event.ID)
		}
		if err := p.Store.MarkEventsDispatched(ctx, ids); err != nil {
			if ctx.Err() == nil {
				p.Logger.Error("outbox dispatch marker failed", "error", err)
			}
			return
		}
		if len(events) < 100 {
			return
		}
	}
}

func (p *Publisher) publishGlobal(ctx context.Context) {
	for ctx.Err() == nil {
		events, err := p.Store.EventsAfterGlobalID(ctx, p.cursor, 100)
		if err != nil {
			if ctx.Err() == nil {
				p.Logger.Error("outbox global read failed", "error", err)
			}
			return
		}
		if len(events) == 0 {
			return
		}
		for _, event := range events {
			p.Hub.Publish(Event{
				ID:          event.ID,
				WorkspaceID: event.WorkspaceID,
				IssueID:     event.IssueID,
				UserID:      event.UserID,
				Type:        event.Type,
				Payload:     event.Payload,
				CreatedAt:   event.CreatedAt,
			})
			p.cursor = event.ID
		}
		if len(events) < 100 {
			return
		}
	}
}
