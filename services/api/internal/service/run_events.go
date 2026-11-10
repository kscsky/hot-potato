package service

import (
	"context"
	"errors"
	"unicode/utf8"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/redact"
	"hotpotato/api/internal/store"
)

type RunEventInput struct {
	Seq     int
	Kind    string
	Content string
	Payload map[string]any
}

func (e *Execution) AppendEvents(
	ctx context.Context,
	runtime domain.Runtime,
	runID, leaseID string,
	inputs []RunEventInput,
) (int, error) {
	if len(inputs) == 0 || len(inputs) > maxEventBatch {
		return 0, apperr.Validation(map[string]string{
			"events": "每批需要 1 到 100 条事件。",
		})
	}
	total := 0
	events := make([]domain.RunEvent, 0, len(inputs))
	for _, input := range inputs {
		switch input.Kind {
		case "status", "stdout", "stderr", "heartbeat":
		default:
			return 0, apperr.Validation(map[string]string{
				"events": "事件类型不合法。",
			})
		}
		if input.Seq <= 0 {
			return 0, apperr.Validation(map[string]string{
				"events": "事件序号必须大于 0。",
			})
		}
		content := redact.Text(input.Content)
		if utf8.RuneCountInString(content) > maxEventContent {
			return 0, apperr.Validation(map[string]string{
				"events": "单条日志最多 8000 个字符。",
			})
		}
		total += len(content)
		if total > maxEventTotal {
			return 0, apperr.Validation(map[string]string{
				"events": "单批日志总量超过限制。",
			})
		}
		events = append(events, domain.RunEvent{
			RunID: runID, Seq: input.Seq, Kind: input.Kind,
			Content: content, Payload: redactEventPayload(input.Payload),
		})
	}

	tx, err := e.Store.Pool.Begin(ctx)
	if err != nil {
		return 0, apperr.Cause(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, _, err := e.Store.ExtendRunLease(
		ctx, tx, runtime.ID, runID, leaseID, LeaseDuration,
	); err != nil {
		if errors.Is(err, store.ErrStaleLease) {
			return 0, staleLease()
		}
		return 0, apperr.Cause(err)
	}
	maxBytes := e.EventMaxBytes
	if maxBytes <= 0 {
		maxBytes = defaultRunEventMaxBytes
	}
	allowed, err := e.Store.ReserveRunLogBytes(ctx, tx, runID, total, maxBytes)
	if err != nil {
		return 0, apperr.Cause(err)
	}

	accepted := 0
	truncated := false
	if allowed {
		accepted, err = e.Store.InsertRunEvents(ctx, tx, runID, events)
		if err != nil {
			return 0, apperr.Cause(err)
		}
	} else if marked, err := e.Store.MarkRunLogTruncated(ctx, tx, runID); err != nil {
		return 0, apperr.Cause(err)
	} else if marked {
		seq, err := e.Store.NextRunEventSeq(ctx, tx, runID)
		if err != nil {
			return 0, apperr.Cause(err)
		}
		if _, err := e.Store.InsertRunEvents(ctx, tx, runID, []domain.RunEvent{{
			RunID: runID, Seq: seq, Kind: "status",
			Content: "log_truncated: 运行日志已达到上限，后续输出不再保存。",
			Payload: map[string]any{"limit_bytes": maxBytes},
		}}); err != nil {
			return 0, apperr.Cause(err)
		}
		truncated = true
	}

	if accepted > 0 || truncated {
		payload := map[string]any{
			"run_id":    runID,
			"count":     accepted,
			"latest":    events[len(events)-1].Seq,
			"runtime":   runtime.Name,
			"truncated": truncated,
		}
		run, err := e.Store.RunByID(ctx, tx, runtime.WorkspaceID, runID)
		if err == nil {
			if err := e.Store.InsertOutboxEvent(
				ctx, tx, runtime.WorkspaceID, run.IssueID, "run.events", payload,
			); err != nil {
				return 0, apperr.Cause(err)
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, apperr.Cause(err)
	}
	return accepted, nil
}

func redactEventPayload(payload map[string]any) map[string]any {
	if payload == nil {
		return nil
	}
	redacted := make(map[string]any, len(payload))
	for key, value := range payload {
		redacted[key] = redactEventValue(value)
	}
	return redacted
}

func redactEventValue(value any) any {
	switch typed := value.(type) {
	case string:
		return redact.Text(typed)
	case map[string]any:
		return redactEventPayload(typed)
	case []any:
		items := make([]any, len(typed))
		for index, item := range typed {
			items[index] = redactEventValue(item)
		}
		return items
	default:
		return value
	}
}

func (e *Execution) ListEvents(ctx context.Context, workspaceID, runID string, after int64, limit int) ([]domain.RunEvent, error) {
	if _, err := e.Store.RunByID(ctx, e.Store.Pool, workspaceID, runID); err != nil {
		if store.IsNotFound(err) {
			return nil, runNotFound()
		}
		return nil, apperr.Cause(err)
	}
	if limit <= 0 {
		limit = 200
	}
	if limit > 500 {
		limit = 500
	}
	events, err := e.Store.RunEventsAfter(ctx, e.Store.Pool, runID, after, limit)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	return events, nil
}
