package service

import (
	"context"
	"net/http"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/ratelimit"
	"hotpotato/api/internal/redact"
)

func allowComment(limiter ratelimit.Limiter, runID string) bool {
	allowed, err := limiter.Allow(context.Background(), runID)
	return err == nil && allowed
}

func (e *Execution) AgentComment(
	ctx context.Context, runtime domain.Runtime, runID, leaseID, body string,
) (domain.Comment, error) {
	if e.CommentLimiter == nil || !allowComment(e.CommentLimiter, runID) {
		return domain.Comment{}, apperr.New(
			http.StatusTooManyRequests,
			"rate_limited",
			"Agent 评论太频繁，请稍后再试。",
		)
	}
	body, err := normalizeCommentBody(redact.Text(body))
	if err != nil {
		return domain.Comment{}, err
	}

	tx, err := e.Store.Pool.Begin(ctx)
	if err != nil {
		return domain.Comment{}, apperr.Cause(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	run, err := e.ownedRunForUpdate(ctx, tx, runtime, runID)
	if err != nil {
		return domain.Comment{}, err
	}
	if run.Status != "running" {
		return domain.Comment{}, runStateChanged()
	}
	if err := e.checkLease(run, leaseID); err != nil {
		return domain.Comment{}, err
	}

	issue, err := e.Store.IssueByID(ctx, tx, runtime.WorkspaceID, run.IssueID)
	if err != nil {
		return domain.Comment{}, apperr.Cause(err)
	}
	comment, err := e.Store.CreateComment(
		ctx, tx, runtime.WorkspaceID, run.IssueID, "agent", &run.AgentID, body,
	)
	if err != nil {
		return domain.Comment{}, apperr.Cause(err)
	}
	payload := map[string]any{
		"comment_id":   comment.ID,
		"issue_id":     run.IssueID,
		"author_kind":  "agent",
		"author_id":    run.AgentID,
		"author_label": comment.AuthorLabel,
		"author_color": comment.AuthorColor,
	}
	if err := e.Store.InsertOutboxEvent(
		ctx, tx, runtime.WorkspaceID, run.IssueID, "comment.created", payload,
	); err != nil {
		return domain.Comment{}, apperr.Cause(err)
	}
	if err := e.Notifier.NotifyComment(
		ctx, tx, runtime.WorkspaceID, issue, comment.ID, "agent", &run.AgentID,
	); err != nil {
		return domain.Comment{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Comment{}, apperr.Cause(err)
	}
	return comment, nil
}
