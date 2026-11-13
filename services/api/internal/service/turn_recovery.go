package service

import (
	"context"
	"strings"
	"unicode/utf8"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/relay"
	"hotpotato/api/internal/store"
)

const (
	maxReturnReason = 1000
	maxRetryNote    = 500
	logTailLines    = 20
)

// ReturnTurn rejects the reviewed handoff back to its holder with a reason.
// The holder re-runs; when resume is set the new run continues in the previous
// run's workspace instead of starting from an empty directory.
func (s *Issues) ReturnTurn(
	ctx context.Context, workspaceID, issueID, turnID string,
	actor Actor, reason string, resume bool,
) error {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return apperr.Validation(map[string]string{"reason": "请填写退回原因。"})
	}
	if utf8.RuneCountInString(reason) > maxReturnReason {
		return apperr.Validation(map[string]string{"reason": "退回原因最多 1000 个字符。"})
	}

	tx, err := s.Store.Pool.Begin(ctx)
	if err != nil {
		return apperr.Cause(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	issue, turn, err := s.lockIssueAndTurn(ctx, tx, workspaceID, issueID, turnID)
	if err != nil {
		return err
	}
	actor.IsIssueCreator = issue.CreatedBy == actor.UserID
	if err := relay.GuardApprove(relay.TurnState(turn.State), relay.Actor{
		UserID: actor.UserID, CanManage: actor.CanManage, IsIssueCreator: actor.IsIssueCreator,
	}); err != nil {
		return mapGuardError(err)
	}

	handoff, err := s.Store.LatestHandoffForTurn(ctx, tx, turn.ID)
	if err != nil {
		if store.IsNotFound(err) {
			return apperr.Conflict("turn_state_changed", "这一棒没有可退回的交接，请刷新后重试。")
		}
		return apperr.Cause(err)
	}
	if err := s.Store.ReturnHandoff(ctx, tx, handoff.ID, reason, actor.UserID); err != nil {
		return apperr.Cause(err)
	}
	if err := s.Store.CancelRunsForTurn(ctx, tx, turn.ID); err != nil {
		return apperr.Cause(err)
	}

	holder, err := s.holderForActivation(ctx, tx, workspaceID, turn)
	if err != nil {
		return err
	}
	activation := relay.Activate(holder.relayHolder(), relay.Options{
		MockEnabled: s.MockEnabled, ManualStart: !s.MockEnabled && !issue.AutoStart,
	})
	reasonPtr := waitingReasonPointer(activation.Reason)
	if err := s.Store.ActivateTurn(ctx, tx, turn.ID, string(activation.State), reasonPtr, nil); err != nil {
		return apperr.Cause(err)
	}
	retry := store.RunRetry{Mode: "fresh", Context: map[string]any{
		"kind":            "return",
		"returned_reason": reason,
	}}
	if resume {
		if previous, lookErr := s.Store.LatestFinishedRunForTurn(ctx, tx, turn.ID); lookErr == nil {
			retry.Mode = "resume"
			retry.FromRunID = &previous.ID
			retry.Context["resume_from_run_id"] = previous.ID
		}
	}
	if activation.NeedsRun {
		if err := s.Injections.EnqueueRunWithRetry(
			ctx, tx, workspaceID, issueID, turn.ID, holder.ID, holder.RuntimeID, 1, 2, retry,
		); err != nil {
			return err
		}
		if err := s.Store.SetTurnPendingRetry(ctx, tx, turn.ID, nil); err != nil {
			return apperr.Cause(err)
		}
	} else {
		// 手动开始或等运行时：退回原因先挂在棒上，启动时再注入 run。
		if err := s.Store.SetTurnPendingRetry(ctx, tx, turn.ID, &retry); err != nil {
			return apperr.Cause(err)
		}
	}

	payload := map[string]any{
		"turn_id":      turn.ID,
		"handoff_id":   handoff.ID,
		"position":     turn.Position,
		"reason":       reason,
		"resume":       resume,
		"holder_kind":  string(holder.Kind),
		"holder_id":    holder.ID,
		"holder_label": holder.Label,
		"state":        string(activation.State),
		"actor_label":  actor.DisplayName,
	}
	if activation.State == relay.StateWaiting {
		payload["waiting_reason"] = string(activation.Reason)
	}
	if err := s.Store.InsertActivity(
		ctx, tx, workspaceID, issueID, "member", &actor.UserID, "turn.returned", payload,
	); err != nil {
		return apperr.Cause(err)
	}
	if err := s.Store.InsertOutboxEvent(
		ctx, tx, workspaceID, issueID, "turn.returned", payload,
	); err != nil {
		return apperr.Cause(err)
	}
	if holder.Kind == relay.HolderMember &&
		(activation.State == relay.StateReady || activation.State == relay.StateRunning) {
		if err := s.Notifier.NotifyTurnAssigned(
			ctx, tx, workspaceID, issueID, holder.ID, &actor.UserID,
		); err != nil {
			return err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return apperr.Cause(err)
	}
	return nil
}

// RetryTurn restarts a turn whose agent run failed. resume=true carries the
// failed run's workspace, error and artifact context into the new run.
func (s *Issues) RetryTurn(
	ctx context.Context, workspaceID, issueID, turnID string,
	actor Actor, resume bool, note string,
) error {
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > maxRetryNote {
		return apperr.Validation(map[string]string{"note": "补充说明最多 500 个字符。"})
	}

	tx, err := s.Store.Pool.Begin(ctx)
	if err != nil {
		return apperr.Cause(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	issue, turn, err := s.lockIssueAndTurn(ctx, tx, workspaceID, issueID, turnID)
	if err != nil {
		return err
	}
	actor.IsIssueCreator = issue.CreatedBy == actor.UserID
	if !actor.CanManage && !actor.IsIssueCreator {
		return apperr.Forbidden("forbidden", "只有任务创建者或管理员可以重试。")
	}
	if turn.State != string(relay.StateWaiting) ||
		turn.WaitingReason == nil ||
		*turn.WaitingReason != string(relay.ReasonAgentFailed) {
		return apperr.Conflict("turn_not_failed", "这一棒当前不在失败待处理状态。")
	}
	if turn.HolderKind != string(relay.HolderAgent) || turn.HolderID == "" {
		return apperr.Conflict("turn_not_agent", "只有智能体承接的棒可以自动重试。")
	}

	previous, previousErr := s.Store.LatestFinishedRunForTurn(ctx, tx, turn.ID)
	if previousErr != nil && !store.IsNotFound(previousErr) {
		return apperr.Cause(previousErr)
	}
	if previousErr != nil {
		resume = false
	}

	contextMap := map[string]any{"kind": "retry"}
	if note != "" {
		contextMap["note"] = note
	}
	if previousErr == nil {
		contextMap["resume_from_run_id"] = previous.ID
		if previous.ErrorCode != nil {
			contextMap["error_code"] = *previous.ErrorCode
		}
		if previous.ErrorMessage != nil {
			contextMap["error_message"] = *previous.ErrorMessage
		}
		if tail, tailErr := runLogTail(ctx, s.Store, tx, previous.ID, logTailLines); tailErr == nil && len(tail) > 0 {
			contextMap["log_tail"] = tail
		}
		if names, nameErr := s.Store.ListRunArtifactNames(ctx, tx, previous.ID); nameErr == nil && len(names) > 0 {
			contextMap["artifacts"] = names
		}
	}
	retry := store.RunRetry{Mode: "fresh", Context: contextMap}
	if resume {
		retry.Mode = "resume"
		retry.FromRunID = &previous.ID
	}

	if err := s.Store.CancelRunsForTurn(ctx, tx, turn.ID); err != nil {
		return apperr.Cause(err)
	}
	holder, err := s.holderForActivation(ctx, tx, workspaceID, turn)
	if err != nil {
		return err
	}
	activation := relay.Activate(holder.relayHolder(), relay.Options{
		MockEnabled: s.MockEnabled, ManualStart: false,
	})
	reasonPtr := waitingReasonPointer(activation.Reason)
	if err := s.Store.ActivateTurn(ctx, tx, turn.ID, string(activation.State), reasonPtr, nil); err != nil {
		return apperr.Cause(err)
	}
	if activation.NeedsRun {
		if err := s.Injections.EnqueueRunWithRetry(
			ctx, tx, workspaceID, issueID, turn.ID, holder.ID, holder.RuntimeID, 1, 1, retry,
		); err != nil {
			return err
		}
		if err := s.Store.SetTurnPendingRetry(ctx, tx, turn.ID, nil); err != nil {
			return apperr.Cause(err)
		}
	} else {
		if err := s.Store.SetTurnPendingRetry(ctx, tx, turn.ID, &retry); err != nil {
			return apperr.Cause(err)
		}
	}

	payload := map[string]any{
		"turn_id":      turn.ID,
		"position":     turn.Position,
		"resume":       resume,
		"state":        string(activation.State),
		"holder_label": holder.Label,
		"actor_label":  actor.DisplayName,
	}
	if note != "" {
		payload["note"] = note
	}
	if resume {
		payload["resume_from_run_id"] = previous.ID
	}
	if activation.State == relay.StateWaiting {
		payload["waiting_reason"] = string(activation.Reason)
	}
	if err := s.Store.InsertActivity(
		ctx, tx, workspaceID, issueID, "member", &actor.UserID, "turn.retried", payload,
	); err != nil {
		return apperr.Cause(err)
	}
	if err := s.Store.InsertOutboxEvent(
		ctx, tx, workspaceID, issueID, "turn.retried", payload,
	); err != nil {
		return apperr.Cause(err)
	}

	if err := tx.Commit(ctx); err != nil {
		return apperr.Cause(err)
	}
	return nil
}

// runLogTail returns the last n non-empty event contents of a run, oldest
// first, so the retry prompt can show how the previous attempt ended.
func runLogTail(
	ctx context.Context, st *store.Store, db store.DB, runID string, n int,
) ([]string, error) {
	events, err := st.RunEventsAfter(ctx, db, runID, 0, 500)
	if err != nil {
		return nil, err
	}
	lines := make([]string, 0, n)
	for _, event := range events {
		content := strings.TrimSpace(event.Content)
		if content == "" {
			continue
		}
		lines = append(lines, truncateRunes(content, 300))
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines, nil
}
