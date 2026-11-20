package service

import (
	"context"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/relay"
	"hotpotato/api/internal/store"
)

type CompleteInput struct {
	Delivered          string
	Summary            string
	NextBrief          string
	OpenQuestions      []string
	Citations          []string
	Contract           HandoffContract
	InputTokens        int64
	OutputTokens       int64
	CacheReadTokens    int64
	CostUSD            float64
	ToolCalls          int
	RepositoryBranch   string
	RepositoryBaseline string
	RepositoryHead     string
}

func (e *Execution) Complete(
	ctx context.Context,
	runtime domain.Runtime,
	runID, leaseID string,
	input CompleteInput,
) error {
	input.Summary = strings.TrimSpace(input.Summary)
	input.NextBrief = strings.TrimSpace(input.NextBrief)
	normalizeHandoffContract(&input.Contract)
	if input.Contract.Status == "" {
		// v1 交接（老 daemon 或模型没填 status）：Complete 语义上就是 done。
		input.Contract.Status = "done"
	}
	// 机器结论：自报 ∧ 机器校验，路由与 UI 以 effective_status 为准。
	input.Contract.DeriveEffectiveStatus()
	input.Contract.Delivered = input.Delivered
	questions := make([]string, 0, len(input.OpenQuestions))
	for _, question := range input.OpenQuestions {
		if trimmed := strings.TrimSpace(question); trimmed != "" {
			questions = append(questions, trimmed)
		}
	}

	tx, err := e.Store.Pool.Begin(ctx)
	if err != nil {
		return apperr.Cause(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	run, err := e.ownedRunForUpdate(ctx, tx, runtime, runID)
	if err != nil {
		return err
	}
	if run.Status == "succeeded" {
		return nil
	}
	if run.CancelRequestedAt != nil {
		return apperr.Conflict("cancel_requested", "这次运行已经请求取消，不能再提交结果。")
	}
	if run.Status != "running" {
		return runStateChanged()
	}
	if err := e.checkLease(run, leaseID); err != nil {
		return err
	}

	turn, err := e.Store.TurnByIDForUpdateLoose(ctx, tx, run.TurnID)
	if err != nil {
		return runNotFound()
	}
	if turn.State != "running" || turn.HolderKind != "agent" || turn.HolderID != run.AgentID {
		if _, err := e.Store.SucceedRun(ctx, tx, runID, outputPayload(input, questions)); err != nil {
			return apperr.Cause(err)
		}
		if err := e.Store.SetRunUsage(ctx, tx, runID, store.RunUsage{
			InputTokens: input.InputTokens, OutputTokens: input.OutputTokens,
			CacheReadTokens: input.CacheReadTokens, CostUSD: input.CostUSD,
			ToolCalls: input.ToolCalls,
		}); err != nil {
			return apperr.Cause(err)
		}
		return tx.Commit(ctx)
	}

	hasNext, err := e.Store.HasLaterTurn(ctx, tx, run.IssueID, turn.Position)
	if err != nil {
		return apperr.Cause(err)
	}
	if fields := relay.ValidateHandoff(input.Summary, input.NextBrief, hasNext, questions); len(fields) > 0 {
		return apperr.Validation(fields)
	}

	ok, err := e.Store.SucceedRun(ctx, tx, runID, outputPayload(input, questions))
	if err != nil {
		return apperr.Cause(err)
	}
	if !ok {
		return runStateChanged()
	}
	if err := e.Store.SetRunUsage(ctx, tx, runID, store.RunUsage{
		InputTokens: input.InputTokens, OutputTokens: input.OutputTokens,
		CacheReadTokens: input.CacheReadTokens, CostUSD: input.CostUSD,
		ToolCalls: input.ToolCalls,
	}); err != nil {
		return apperr.Cause(err)
	}
	contractJSON, err := json.Marshal(input.Contract)
	if err != nil {
		return apperr.Cause(err)
	}
	handoff, err := e.Store.CreateHandoff(
		ctx, tx, run.TurnID, "agent", run.AgentID,
		input.Summary, input.NextBrief, questions, contractJSON, nil,
	)
	if err != nil {
		return apperr.Cause(err)
	}
	if err := e.Store.SetTurnReview(ctx, tx, run.TurnID); err != nil {
		return apperr.Cause(err)
	}
	if input.RepositoryBranch != "" || input.RepositoryHead != "" {
		if err := e.Store.SetRunRepositoryMetadata(
			ctx, tx, run.ID, input.RepositoryBranch,
			input.RepositoryBaseline, input.RepositoryHead,
		); err != nil {
			return apperr.Cause(err)
		}
		if input.RepositoryBaseline != "" {
			if err := e.Store.SetIssueRepositoryBaselineIfEmpty(
				ctx, tx, run.IssueID, input.RepositoryBaseline,
			); err != nil {
				return apperr.Cause(err)
			}
		}
	}
	citationLabels := normalizeCitationLabels(input.Citations)
	unknownCitations, err := e.Injections.CompleteCitations(ctx, tx, run.ID, citationLabels)
	if err != nil {
		return err
	}
	if len(unknownCitations) > 0 {
		if err := e.Store.InsertActivity(
			ctx, tx, runtime.WorkspaceID, run.IssueID, "agent", &run.AgentID,
			"run.citation_unknown", map[string]any{
				"run_id":      run.ID,
				"labels":      unknownCitations,
				"turn_id":     run.TurnID,
				"actor_label": "未知记忆引用",
			},
		); err != nil {
			return apperr.Cause(err)
		}
	}
	agentLabel := e.agentName(ctx, tx, run)
	payload := map[string]any{
		"turn_id":     run.TurnID,
		"run_id":      run.ID,
		"handoff_id":  handoff.ID,
		"agent_label": agentLabel,
		"actor_label": agentLabel,
	}
	actorID := run.AgentID
	if err := e.Store.InsertActivity(
		ctx, tx, runtime.WorkspaceID, run.IssueID, "agent", &actorID, "turn.review_requested", payload,
	); err != nil {
		return apperr.Cause(err)
	}
	if err := e.Store.InsertOutboxEvent(
		ctx, tx, runtime.WorkspaceID, run.IssueID, "turn.review_requested", payload,
	); err != nil {
		return apperr.Cause(err)
	}
	if err := e.Store.InsertOutboxEvent(
		ctx, tx, runtime.WorkspaceID, run.IssueID, "run.updated",
		map[string]any{"run_id": run.ID, "status": "succeeded"},
	); err != nil {
		return apperr.Cause(err)
	}
	if err := e.Notifier.NotifyReviewReady(
		ctx, tx, runtime.WorkspaceID, run.IssueID, &actorID,
	); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return apperr.Cause(err)
	}
	e.ReleaseRepositoryBusy(ctx, run.IssueID)
	return nil
}

type FailInput struct {
	Code               string
	Message            string
	Outcome            string
	RepositoryBranch   string
	RepositoryBaseline string
	RepositoryHead     string
	// 失败分类：infra（基础设施，daemon 已自动重试过）/parse（结果解析）/
	// exit（进程退出码）/timeout（超时）。UI 据此区分「模型犯蠢」与「平台故障」。
	FailureClass   string
	FailureSubtype string
	FailureExcerpt string
}

var nonRetryableRunFailures = map[string]bool{
	"cli_not_found":       true,
	"cli_start_failed":    true,
	"cli_exit":            true,
	"invalid_handoff":     true,
	"invalid_output":      true,
	"workdir_error":       true,
	"cancelled":           true,
	"timeout":             true,
	"adapter_unavailable": true,
}

func (e *Execution) Fail(
	ctx context.Context,
	runtime domain.Runtime,
	runID, leaseID string,
	input FailInput,
) error {
	input.Code = strings.TrimSpace(input.Code)
	if input.Code == "" {
		input.Code = "runner_error"
	}
	if input.Code == "cancelled" {
		input.Message = "用户取消了这次运行。"
	}

	outcome := strings.TrimSpace(input.Outcome)
	if outcome == "" {
		if input.Code == "cancelled" || input.Code == "timeout" {
			outcome = "cancelled"
		} else {
			outcome = "failed"
		}
	}
	if outcome != "failed" && outcome != "cancelled" {
		return apperr.Validation(map[string]string{
			"outcome": "outcome 只能是 failed 或 cancelled。",
		})
	}
	cancelled := outcome == "cancelled"

	input.Message = strings.TrimSpace(input.Message)
	if utf8.RuneCountInString(input.Message) > 500 {
		input.Message = string([]rune(input.Message)[:500])
	}

	tx, err := e.Store.Pool.Begin(ctx)
	if err != nil {
		return apperr.Cause(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	run, err := e.ownedRunForUpdate(ctx, tx, runtime, runID)
	if err != nil {
		return err
	}
	if run.Status == "failed" || run.Status == "cancelled" {
		return nil
	}
	if run.Status != "running" {
		return runStateChanged()
	}
	if err := e.checkLease(run, leaseID); err != nil {
		return err
	}
	if input.RepositoryBranch != "" || input.RepositoryHead != "" {
		if err := e.Store.SetRunRepositoryMetadata(
			ctx, tx, runID, input.RepositoryBranch,
			input.RepositoryBaseline, input.RepositoryHead,
		); err != nil {
			return apperr.Cause(err)
		}
		if input.RepositoryBaseline != "" {
			if err := e.Store.SetIssueRepositoryBaselineIfEmpty(
				ctx, tx, run.IssueID, input.RepositoryBaseline,
			); err != nil {
				return apperr.Cause(err)
			}
		}
	}
	if cancelled {
		if _, err := e.Store.MarkRunCancelled(ctx, tx, runID, input.Code, input.Message); err != nil {
			return apperr.Cause(err)
		}
	} else if _, err := e.Store.FailRun(
		ctx, tx, runID, input.Code, input.Message,
		input.FailureClass, input.FailureSubtype,
		truncateRunes(strings.TrimSpace(input.FailureExcerpt), 8000),
	); err != nil {
		return apperr.Cause(err)
	}

	turn, err := e.Store.TurnByIDForUpdateLoose(ctx, tx, run.TurnID)
	if err != nil {
		return apperr.Cause(err)
	}
	if turn.State == "running" {
		waitingReason := string(relay.ReasonAgentFailed)
		switch input.Code {
		case "repository_missing", "repository_busy", "repository_unsupported",
			"adapter_unavailable":
			waitingReason = input.Code
		}
		switch {
		case cancelled, nonRetryableRunFailures[input.Code],
			input.Code == "repository_missing", input.Code == "repository_busy",
			input.Code == "repository_unsupported":
			if err := e.Store.SetTurnWaiting(ctx, tx, run.TurnID, waitingReason); err != nil {
				return apperr.Cause(err)
			}
			e.turnWaitingEvent(ctx, tx, runtime, run, waitingReason, input.Code)
			if !cancelled {
				if err := e.Notifier.NotifyRunFailed(
					ctx, tx, runtime.WorkspaceID, run.IssueID, turn.Position,
				); err != nil {
					return err
				}
			}
		case run.Attempt < run.MaxAttempts:
			if err := e.retry(ctx, tx, run, runtime); err != nil {
				return err
			}
		default:
			if err := e.Store.SetTurnWaiting(ctx, tx, run.TurnID, string(relay.ReasonAgentFailed)); err != nil {
				return apperr.Cause(err)
			}
			e.turnWaitingEvent(ctx, tx, runtime, run, "agent_failed", input.Code)
			if err := e.Notifier.NotifyRunFailed(
				ctx, tx, runtime.WorkspaceID, run.IssueID, turn.Position,
			); err != nil {
				return err
			}
		}
	}
	status := "failed"
	if cancelled {
		status = "cancelled"
	}
	if err := e.Store.InsertOutboxEvent(
		ctx, tx, runtime.WorkspaceID, run.IssueID, "run.updated",
		map[string]any{"run_id": run.ID, "status": status, "error_code": input.Code},
	); err != nil {
		return apperr.Cause(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return apperr.Cause(err)
	}
	e.ReleaseRepositoryBusy(ctx, run.IssueID)
	return nil
}

// ReleaseRepositoryBusy starts the next serialized run after the direct-mode
// repository lock holder finished.
func (e *Execution) ReleaseRepositoryBusy(ctx context.Context, issueID string) {
	repositoryID, err := e.Store.RepositoryIDForIssue(ctx, e.Store.Pool, issueID)
	if err != nil || repositoryID == "" {
		return
	}
	tx, err := e.Store.Pool.Begin(ctx)
	if err != nil {
		return
	}
	defer func() { _ = tx.Rollback(ctx) }()
	busy, err := e.Store.NextRepositoryBusyTurn(ctx, tx, repositoryID)
	if err != nil || busy == nil {
		return
	}
	execution, err := e.Store.AgentExecution(ctx, tx, busy.WorkspaceID, busy.AgentID)
	if err != nil {
		return
	}
	if err := e.Store.ActivateTurn(ctx, tx, busy.TurnID, "running", nil, nil); err != nil {
		return
	}
	if err := e.Injections.EnqueueRun(
		ctx, tx, busy.WorkspaceID, busy.IssueID, busy.TurnID, busy.AgentID,
		execution.RuntimeID, 1, 2,
	); err != nil {
		return
	}
	payload := map[string]any{
		"turn_id": busy.TurnID, "issue_id": busy.IssueID,
		"reason": "repository_busy", "actor_label": "仓库空闲，自动继续",
	}
	_ = e.Store.InsertActivity(
		ctx, tx, busy.WorkspaceID, busy.IssueID, "system", nil, "turn.started", payload,
	)
	_ = e.Store.InsertOutboxEvent(
		ctx, tx, busy.WorkspaceID, busy.IssueID, "turn.started", payload,
	)
	_ = tx.Commit(ctx)
}

func (e *Execution) ownedRunForUpdate(
	ctx context.Context,
	tx store.DB,
	runtime domain.Runtime,
	runID string,
) (domain.Run, error) {
	run, err := e.Store.RunByIDForUpdate(ctx, tx, runtime.WorkspaceID, runID)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.Run{}, runNotFound()
		}
		return domain.Run{}, apperr.Cause(err)
	}
	if run.RuntimeID == nil || *run.RuntimeID != runtime.ID {
		return domain.Run{}, runNotFound()
	}
	return run, nil
}

func (e *Execution) checkLease(run domain.Run, leaseID string) error {
	if run.LeaseID == nil || *run.LeaseID != leaseID {
		return staleLease()
	}
	if run.LeaseExpiresAt == nil || run.LeaseExpiresAt.Before(time.Now()) {
		return leaseExpired()
	}
	return nil
}

func (e *Execution) agentName(ctx context.Context, tx store.DB, run domain.Run) string {
	agent, err := e.Store.AgentByID(ctx, tx, run.WorkspaceID, run.AgentID)
	if err != nil {
		return ""
	}
	return agent.Name
}

func normalizeCitationLabels(labels []string) []string {
	normalized := []string{}
	seen := map[string]bool{}
	for _, label := range labels {
		value := strings.Trim(strings.TrimSpace(label), "[]")
		value = strings.ToUpper(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		normalized = append(normalized, value)
	}
	return normalized
}

func outputPayload(input CompleteInput, questions []string) map[string]any {
	if questions == nil {
		questions = []string{}
	}
	citations := normalizeCitationLabels(input.Citations)
	if citations == nil {
		citations = []string{}
	}
	return map[string]any{
		"delivered":      input.Delivered,
		"summary":        input.Summary,
		"next_brief":     input.NextBrief,
		"open_questions": questions,
		"citations":      citations,
		"contract":       input.Contract,
	}
}
