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

func (e *Execution) AppendInvocationEvents(
	ctx context.Context,
	runtime domain.Runtime,
	invocationID, leaseID string,
	inputs []RunEventInput,
) (int, error) {
	if len(inputs) == 0 || len(inputs) > maxEventBatch {
		return 0, apperr.Validation(map[string]string{
			"events": "每批需要 1 到 100 条事件。",
		})
	}
	events := make([]domain.InvocationEvent, 0, len(inputs))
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
		events = append(events, domain.InvocationEvent{
			InvocationID: invocationID, Seq: input.Seq, Kind: input.Kind,
			Content: content, Payload: redactEventPayload(input.Payload),
		})
	}

	tx, err := e.Store.Pool.Begin(ctx)
	if err != nil {
		return 0, apperr.Cause(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, _, err := e.Store.ExtendInvocationLease(
		ctx, tx, runtime.ID, invocationID, leaseID, LeaseDuration,
	); err != nil {
		if errors.Is(err, store.ErrStaleLease) || store.IsInvalidUUID(err) {
			return 0, staleLease()
		}
		return 0, apperr.Cause(err)
	}
	accepted, err := e.Store.InsertInvocationEvents(ctx, tx, invocationID, events)
	if err != nil {
		return 0, apperr.Cause(err)
	}

	if accepted > 0 {
		invocation, lookErr := e.Store.InvocationByID(
			ctx, tx, runtime.WorkspaceID, invocationID,
		)
		if lookErr == nil {
			payload := map[string]any{
				"invocation_id": invocationID,
				"count":         accepted,
				"latest":        events[len(events)-1].Seq,
				"runtime":       runtime.Name,
			}
			if err := e.Store.InsertOutboxEvent(
				ctx, tx, runtime.WorkspaceID, invocation.IssueID,
				"invocation.events", payload,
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

func (e *Execution) ListInvocationEvents(
	ctx context.Context, workspaceID, invocationID string, after int64, limit int,
) ([]domain.InvocationEvent, error) {
	if _, err := e.Store.InvocationByID(ctx, e.Store.Pool, workspaceID, invocationID); err != nil {
		if store.IsNotFound(err) {
			return nil, apperr.NotFound("invocation_not_found", "找不到这次调用")
		}
		return nil, apperr.Cause(err)
	}
	if limit <= 0 {
		limit = 200
	}
	if limit > 500 {
		limit = 500
	}
	events, err := e.Store.InvocationEventsAfter(ctx, e.Store.Pool, invocationID, after, limit)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	return events, nil
}
