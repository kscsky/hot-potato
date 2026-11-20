package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/relay"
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
	Delivered       string
	Summary         string
	NextBrief       string
	OpenQuestions   []string
	Citations       []string
	Clarify         json.RawMessage
	InputTokens     int64
	OutputTokens    int64
	CacheReadTokens int64
	CostUSD         float64
	ToolCalls       int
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
	if len(result.Clarify) == 0 {
		if body == "" {
			return apperr.Validation(map[string]string{
				"delivered": "调用结果不能为空。",
			})
		}
		body = truncateRunes(body, 8000)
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
	if err := e.Store.SetInvocationUsage(ctx, tx, invocation.ID, store.InvocationUsage{
		InputTokens:     result.InputTokens,
		OutputTokens:    result.OutputTokens,
		CacheReadTokens: result.CacheReadTokens,
		CostUSD:         result.CostUSD,
		ToolCalls:       result.ToolCalls,
	}); err != nil {
		return apperr.Cause(err)
	}
	if invocation.Intent == IntentClarify {
		payload := result.Clarify
		if len(payload) == 0 {
			payload = []byte(body)
		}
		if len(payload) == 0 {
			return apperr.Validation(map[string]string{"clarify": "预检结果为空。"})
		}
		if err := applyClarifyResult(ctx, e.Store, tx, invocation, payload); err != nil {
			return err
		}
		if err := e.Store.SaveInvocationResult(ctx, tx, invocation.ID, payload); err != nil {
			return apperr.Cause(err)
		}
		if err := e.Store.FinishInvocation(ctx, tx, invocation.ID, "done", "", "", nil); err != nil {
			return apperr.Cause(err)
		}
		return tx.Commit(ctx)
	}
	questions := make([]string, 0, len(result.OpenQuestions))
	for _, question := range result.OpenQuestions {
		if trimmed := strings.TrimSpace(question); trimmed != "" {
			questions = append(questions, trimmed)
		}
	}
	resultPayload, err := json.Marshal(map[string]any{
		"delivered":      body,
		"summary":        summary,
		"next_brief":     strings.TrimSpace(result.NextBrief),
		"open_questions": questions,
		"citations":      result.Citations,
	})
	if err != nil {
		return apperr.Internal()
	}
	if err := e.Store.SaveInvocationResult(ctx, tx, invocation.ID, resultPayload); err != nil {
		return apperr.Cause(err)
	}
	if invocation.Intent == IntentPromoteTurn {
		handoffSummary := summary
		if handoffSummary == "" {
			handoffSummary = body
		}
		newTurnID, promotionErr := e.applyTurnPromotion(
			ctx, tx, invocation, handoffSummary, result.NextBrief, questions,
		)
		if promotionErr != nil {
			_ = e.Store.SetInvocationPromotion(
				ctx, tx, invocation.ID, promotionRejected,
				promotionErr.Error(), nil, nil, invocation.PromotedBy,
			)
		} else if newTurnID != "" {
			_ = e.Store.SetInvocationPromotion(
				ctx, tx, invocation.ID, promotionApplied,
				"", &newTurnID, nil, invocation.PromotedBy,
			)
		}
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
	if invocation.Intent == IntentCreateIssue {
		e.applyCreateIssuePromotion(ctx, invocation, body)
	}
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
	failureClass, failureSubtype string,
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
	if invocation.Intent == IntentClarify {
		if err := failClarifyResult(ctx, e.Store, tx, invocation, message, failureClass, failureSubtype); err != nil {
			return err
		}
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

func (e *Execution) applyTurnPromotion(
	ctx context.Context, tx store.DB,
	invocation domain.Invocation, summary, nextBrief string, questions []string,
) (string, error) {
	if invocation.PromotionStatus != promotionPending || invocation.PromotedTurnID == nil {
		return "", nil
	}
	issue, err := e.Store.IssueByIDForUpdate(
		ctx, tx, invocation.WorkspaceID, invocation.IssueID,
	)
	if err != nil {
		return "", apperr.Conflict("promotion_stale", "任务状态已经变化，无法升级。")
	}
	source, err := e.Store.TurnByIDForUpdate(
		ctx, tx, invocation.IssueID, *invocation.PromotedTurnID,
	)
	if err != nil || source.State != "ready" || source.HolderKind != "member" {
		return "", apperr.Conflict("no_promotable_turn", "当前回合已经不能再接手。")
	}
	if !e.promotionAllowed(ctx, tx, invocation, issue, source) {
		return "", apperr.Forbidden("promotion_not_allowed", "你没有权限升级这个回合。")
	}
	agent, err := e.Store.AgentByID(
		ctx, tx, invocation.WorkspaceID, invocation.AgentID,
	)
	if err != nil {
		return "", apperr.Conflict("agent_unavailable", "智能体已经不可用。")
	}
	hasNext, err := e.Store.HasLaterTurn(ctx, tx, invocation.IssueID, source.Position)
	if err != nil {
		return "", apperr.Cause(err)
	}
	if fields := relay.ValidateHandoff(
		summary, strings.TrimSpace(nextBrief), hasNext, questions,
	); len(fields) > 0 {
		return "", apperr.Validation(fields)
	}
	if err := e.Store.ShiftTurnPositionsAfter(
		ctx, tx, invocation.IssueID, source.Position,
	); err != nil {
		return "", apperr.Cause(err)
	}
	newTurn, err := e.Store.CreateTurn(
		ctx, tx, invocation.IssueID, source.Position+1,
		fmt.Sprintf(promotionTurnTitle, agent.Name),
		truncateRunes(strings.TrimSpace(invocation.Prompt), 2000),
		"agent", agent.ID, agent.Name, agent.Color,
	)
	if err != nil {
		return "", apperr.Cause(err)
	}
	if err := e.Store.CompleteTurn(ctx, tx, source.ID, string(relay.StateDone)); err != nil {
		return "", apperr.Cause(err)
	}
	if err := e.Store.ActivateTurn(ctx, tx, newTurn.ID, "review", nil, nil); err != nil {
		return "", apperr.Cause(err)
	}
	handoff, err := e.Store.CreateHandoff(
		ctx, tx, newTurn.ID, "agent", agent.ID,
		summary, strings.TrimSpace(nextBrief), questions, nil, nil,
	)
	if err != nil {
		return "", apperr.Cause(err)
	}
	payload := map[string]any{
		"turn_id": newTurn.ID, "source_turn_id": source.ID,
		"handoff_id": handoff.ID, "invocation_id": invocation.ID,
		"agent_label": agent.Name, "actor_label": agent.Name,
	}
	if err := e.Store.InsertActivity(
		ctx, tx, invocation.WorkspaceID, invocation.IssueID,
		"agent", &agent.ID, "turn.promoted", payload,
	); err != nil {
		return "", apperr.Cause(err)
	}
	if err := e.Store.InsertOutboxEvent(
		ctx, tx, invocation.WorkspaceID, invocation.IssueID,
		"turn.review_requested", payload,
	); err != nil {
		return "", apperr.Cause(err)
	}
	if err := e.Notifier.NotifyReviewReady(
		ctx, tx, invocation.WorkspaceID, invocation.IssueID, &agent.ID,
	); err != nil {
		return "", err
	}
	return newTurn.ID, nil
}

func (e *Execution) promotionAllowed(
	ctx context.Context, tx store.DB,
	invocation domain.Invocation, issue domain.Issue, turn domain.Turn,
) bool {
	if invocation.TriggerEndpointID != nil {
		endpoint, err := e.Store.TriggerEndpointByID(
			ctx, tx, invocation.WorkspaceID, *invocation.TriggerEndpointID,
		)
		if err == nil && endpoint.Intent == IntentPromoteTurn {
			return true
		}
	}
	actorID := ""
	if invocation.PromotedBy != nil {
		actorID = *invocation.PromotedBy
	} else if invocation.CreatedBy != nil {
		actorID = *invocation.CreatedBy
	}
	if actorID == "" {
		return false
	}
	if issue.CreatedBy == actorID ||
		(turn.HolderKind == "member" && turn.HolderID == actorID) {
		return true
	}
	membership, err := e.Store.MembershipFor(
		ctx, tx, invocation.WorkspaceID, actorID,
	)
	return err == nil && membership.CanManage()
}

func (e *Execution) applyCreateIssuePromotion(
	ctx context.Context, invocation domain.Invocation, body string,
) {
	playbookID, projectID := "", ""
	if invocation.PromotionPlaybookID != nil {
		playbookID = *invocation.PromotionPlaybookID
	}
	if invocation.PromotionProjectID != nil {
		projectID = *invocation.PromotionProjectID
	}
	e.applyCreateIssuePromotionWithConfig(ctx, invocation, body, playbookID, projectID)
}

func (e *Execution) applyCreateIssuePromotionWithConfig(
	ctx context.Context, invocation domain.Invocation, body, playbookOverride, projectOverride string,
) {
	if invocation.PromotionStatus != promotionPending {
		return
	}
	reject := func(message string) {
		_ = e.Store.SetInvocationPromotion(
			ctx, e.Store.Pool, invocation.ID, promotionRejected,
			truncateRunes(message, 500), nil, nil, invocation.PromotedBy,
		)
	}
	if e.Playbooks == nil {
		reject("路线模板服务不可用。")
		return
	}
	playbookID, projectID := strings.TrimSpace(playbookOverride), strings.TrimSpace(projectOverride)
	var endpointActorID string
	if invocation.TriggerEndpointID != nil {
		endpoint, err := e.Store.TriggerEndpointByID(
			ctx, e.Store.Pool, invocation.WorkspaceID, *invocation.TriggerEndpointID,
		)
		if err == nil {
			if playbookID == "" && endpoint.PlaybookID != nil {
				playbookID = *endpoint.PlaybookID
			}
			if projectID == "" && endpoint.ProjectID != nil {
				projectID = *endpoint.ProjectID
			}
			if endpoint.CreatedBy != nil {
				endpointActorID = *endpoint.CreatedBy
			}
		}
	}
	issue, err := e.Store.IssueByID(
		ctx, e.Store.Pool, invocation.WorkspaceID, invocation.IssueID,
	)
	if err != nil {
		reject("找不到来源任务。")
		return
	}
	if playbookID == "" {
		if issue.PlaybookID == nil {
			reject("来源任务没有绑定路线模板，无法新建任务。")
			return
		}
		playbookID = *issue.PlaybookID
	}
	if projectID == "" && issue.ProjectID != nil {
		projectID = *issue.ProjectID
	}
	actorID := endpointActorID
	if invocation.PromotedBy != nil {
		actorID = *invocation.PromotedBy
	} else if invocation.CreatedBy != nil {
		actorID = *invocation.CreatedBy
	}
	if actorID == "" {
		reject("找不到升级操作人。")
		return
	}
	user, err := e.Store.UserByID(ctx, e.Store.Pool, actorID)
	if err != nil {
		reject("升级操作人已经不存在。")
		return
	}
	membership, err := e.Store.MembershipFor(
		ctx, e.Store.Pool, invocation.WorkspaceID, actorID,
	)
	if err != nil {
		reject("升级操作人不在当前工作区。")
		return
	}
	actor := Actor{
		UserID: actorID, DisplayName: user.DisplayName,
		CanManage: membership.CanManage(), IsIssueCreator: issue.CreatedBy == actorID,
		Automated: true,
	}
	newIssueID, err := e.Playbooks.Dispatch(
		ctx, invocation.WorkspaceID, actor, playbookID,
		DispatchInput{
			Title: issueTitleFromPrompt(body), Description: body,
			ProjectID: projectID,
		},
	)
	if err != nil {
		reject(err.Error())
		return
	}
	if err := e.Store.SetInvocationPromotion(
		ctx, e.Store.Pool, invocation.ID, promotionApplied,
		"", nil, &newIssueID, &actorID,
	); err != nil {
		return
	}
	_ = e.Store.InsertActivity(
		ctx, e.Store.Pool, invocation.WorkspaceID, invocation.IssueID,
		"member", &actorID, "issue.promoted", map[string]any{
			"invocation_id": invocation.ID, "new_issue_id": newIssueID,
			"actor_label": actor.DisplayName,
		},
	)
	_ = e.Store.InsertActivity(
		ctx, e.Store.Pool, invocation.WorkspaceID, newIssueID,
		"system", nil, "issue.created_from_invocation", map[string]any{
			"invocation_id": invocation.ID, "source_issue_id": invocation.IssueID,
			"actor_label": actor.DisplayName,
		},
	)
}

func issueTitleFromPrompt(body string) string {
	for _, line := range strings.Split(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		trimmed = strings.TrimPrefix(trimmed, "@")
		if utf8.RuneCountInString(trimmed) > 200 {
			trimmed = string([]rune(trimmed)[:200])
		}
		return trimmed
	}
	return "外部触发任务"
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
		if invocation.Intent == IntentClarify {
			_ = failClarifyResult(ctx, e.Store, tx, invocation, "运行时未在租约内上报进度。", "infra", "运行时失联")
		}
		_ = e.Store.FinishInvocation(
			ctx, tx, invocation.ID, "failed", "worker_lost", "运行时未在租约内上报进度。", nil,
		)
		_ = tx.Commit(ctx)
	}
}
