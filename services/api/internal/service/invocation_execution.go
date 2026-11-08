package service

import (
	"context"
	"strings"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/store"
)

func (e *Execution) ClaimInvocation(
	ctx context.Context, runtime domain.Runtime,
) (*store.DaemonInvocationContext, error) {
	return e.Store.ClaimDaemonInvocation(ctx, e.Store.Pool, runtime.ID, LeaseDuration)
}

func (e *Execution) InvocationHeartbeat(
	ctx context.Context, runtime domain.Runtime, invocationID, leaseID string,
) (bool, time.Time, error) {
	cancelRequested, expiresAt, err := e.Store.ExtendInvocationLease(
		ctx, e.Store.Pool, runtime.ID, invocationID, leaseID, LeaseDuration,
	)
	if err != nil {
		if err == store.ErrStaleLease {
			return false, time.Time{}, staleLease()
		}
		return false, time.Time{}, apperr.Cause(err)
	}
	return cancelRequested, expiresAt, nil
}

type InvocationResult struct {
	Delivered string
	Summary   string
}

func (e *Execution) CompleteInvocation(
	ctx context.Context, runtime domain.Runtime,
	invocationID, leaseID string, result InvocationResult,
) error {
	delivered := strings.TrimSpace(result.Delivered)
	summary := strings.TrimSpace(result.Summary)
	body := delivered
	if body == "" {
		body = summary
	}
	if body == "" {
		return apperr.Validation(map[string]string{
			"delivered": "调用结果不能为空。",
		})
	}
	body = truncateRunes(body, 8000)

	tx, err := e.Store.Pool.Begin(ctx)
	if err != nil {
		return apperr.Cause(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	invocation, err := e.storeInvocationForCompletion(ctx, tx, runtime, invocationID, leaseID)
	if err != nil {
		return err
	}
	if invocation.Status != "running" {
		return runStateChanged()
	}
	if invocation.Source == "chat" {
		sessionID, err := e.Store.ChatSessionIDForMessage(ctx, tx, invocation.SourceRef)
		if err != nil {
			return apperr.Cause(err)
		}
		if _, err := e.Store.CreateChatMessage(
			ctx, tx, sessionID, "agent", &invocation.AgentID, body, &invocation.ID,
		); err != nil {
			return apperr.Cause(err)
		}
		if err := e.Store.FinishInvocation(ctx, tx, invocation.ID, "done", "", "", nil); err != nil {
			return apperr.Cause(err)
		}
		if err := tx.Commit(ctx); err != nil {
			return apperr.Cause(err)
		}
		return nil
	}
	comment, err := e.Store.CreateComment(
		ctx, tx, invocation.WorkspaceID, invocation.IssueID,
		"agent", &invocation.AgentID, body,
	)
	if err != nil {
		return apperr.Cause(err)
	}
	if err := e.Store.InsertOutboxEvent(
		ctx, tx, invocation.WorkspaceID, invocation.IssueID, "comment.created",
		map[string]any{
			"comment_id": comment.ID, "issue_id": invocation.IssueID,
			"author_kind": "agent", "author_id": invocation.AgentID,
			"author_label": invocation.AgentName, "author_color": "",
			"invocation_id": invocation.ID,
		},
	); err != nil {
		return apperr.Cause(err)
	}
	if issue, err := e.Store.IssueByID(ctx, tx, invocation.WorkspaceID, invocation.IssueID); err == nil {
		if err := e.Notifier.NotifyComment(
			ctx, tx, invocation.WorkspaceID, issue, comment.ID, "agent", &invocation.AgentID,
		); err != nil {
			return err
		}
	}
	if err := e.Store.FinishInvocation(ctx, tx, invocation.ID, "done", "", "", &comment.ID); err != nil {
		return apperr.Cause(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return apperr.Cause(err)
	}
	invocation.ResultCommentID = &comment.ID
	if e.Replier != nil {
		replyCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = e.Replier.Reply(replyCtx, invocation, body)
	}
	return nil
}

func (e *Execution) FailInvocation(
	ctx context.Context, runtime domain.Runtime,
	invocationID, leaseID, code, message, outcome string,
) error {
	code = strings.TrimSpace(code)
	if code == "" {
		code = "invocation_error"
	}
	message = truncateRunes(strings.TrimSpace(message), 500)
	status := "failed"
	if outcome == "cancelled" || code == "cancelled" {
		status = "cancelled"
	}
	tx, err := e.Store.Pool.Begin(ctx)
	if err != nil {
		return apperr.Cause(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	invocation, err := e.storeInvocationForCompletion(ctx, tx, runtime, invocationID, leaseID)
	if err != nil {
		return err
	}
	if invocation.Status != "running" {
		return runStateChanged()
	}
	if err := e.Store.FinishInvocation(ctx, tx, invocation.ID, status, code, message, nil); err != nil {
		return apperr.Cause(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return apperr.Cause(err)
	}
	return nil
}

func (e *Execution) storeInvocationForCompletion(
	ctx context.Context, tx store.DB, runtime domain.Runtime, invocationID, leaseID string,
) (domain.Invocation, error) {
	invocation, err := e.Store.InvocationByIDForUpdate(ctx, tx, runtime.WorkspaceID, invocationID)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.Invocation{}, apperr.NotFound("invocation_not_found", "找不到这次调用")
		}
		return domain.Invocation{}, apperr.Cause(err)
	}
	if invocation.Status == "done" || invocation.Status == "failed" || invocation.Status == "cancelled" {
		return domain.Invocation{}, runStateChanged()
	}
	if invocation.RuntimeID == nil || *invocation.RuntimeID != runtime.ID ||
		invocation.LeaseID == nil || *invocation.LeaseID != leaseID {
		return domain.Invocation{}, staleLease()
	}
	return invocation, nil
}

func (e *Execution) RecoverExpiredInvocations(ctx context.Context) {
	items, err := e.Store.ExpiredInvocationLeases(ctx)
	if err != nil {
		return
	}
	for _, candidate := range items {
		tx, err := e.Store.Pool.Begin(ctx)
		if err != nil {
			continue
		}
		invocation, err := e.Store.InvocationByIDForUpdate(
			ctx, tx, candidate.WorkspaceID, candidate.ID,
		)
		if err != nil || invocation.Status != "running" ||
			invocation.LeaseExpiresAt == nil || invocation.LeaseExpiresAt.After(time.Now()) {
			_ = tx.Rollback(ctx)
			continue
		}
		_ = e.Store.FinishInvocation(
			ctx, tx, invocation.ID, "failed", "worker_lost", "运行时未在租约内上报进度。", nil,
		)
		_ = tx.Commit(ctx)
	}
}
