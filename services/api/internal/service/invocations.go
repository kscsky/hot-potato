package service

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/store"
)

const (
	maxInvocationPrompt   = 20000
	maxMentionsPerComment = 3
	mentionWindow         = 5 * time.Minute
	mentionLimit          = 3
)

type Invocations struct {
	Store *store.Store
}

func NewInvocations(st *store.Store) *Invocations {
	return &Invocations{Store: st}
}

type InvocationRequest struct {
	WorkspaceID         string
	IssueID             string
	AgentID             string
	Prompt              string
	KnowledgeNote       string
	Source              string
	SourceRef           string
	TriggerEndpointID   *string
	ChannelConnectionID *string
	ReplyRef            string
	Intent              string
	PromotedTurnID      *string
	RuntimeID           *string
	CreatedBy           *string
}

const (
	IntentAnswer       = "answer"
	IntentPromoteTurn  = "promote_turn"
	IntentCreateIssue  = "create_issue"
	IntentClarify      = "clarify"
	promotionNone      = "none"
	promotionPending   = "pending"
	promotionApplied   = "applied"
	promotionRejected  = "rejected"
	promotionTurnTitle = "接管：%s"
)

var invocationSources = map[string]bool{
	"comment": true, "webhook": true, "slack": true,
	"telegram": true, "lark": true, "chat": true, "clarify": true,
}

var invocationIntents = map[string]bool{
	IntentAnswer: true, IntentPromoteTurn: true, IntentCreateIssue: true,
	IntentClarify: true,
}

func normalizeInvocationIntent(raw string) (string, bool) {
	raw = strings.ToLower(strings.TrimSpace(raw))
	if raw == "" {
		return IntentAnswer, true
	}
	return raw, invocationIntents[raw]
}

func promotionStatusFor(intent string) string {
	if intent == IntentAnswer || intent == IntentClarify {
		return promotionNone
	}
	return promotionPending
}

func (i *Invocations) Enqueue(
	ctx context.Context, req InvocationRequest,
) (domain.Invocation, error) {
	prompt := strings.TrimSpace(req.Prompt)
	if prompt == "" || utf8.RuneCountInString(prompt) > maxInvocationPrompt {
		return domain.Invocation{}, apperr.Validation(map[string]string{
			"prompt": "指令不能为空，且最多 20000 个字符。",
		})
	}
	if !invocationSources[req.Source] {
		return domain.Invocation{}, apperr.Validation(map[string]string{
			"source": "未知的调用来源。",
		})
	}
	intent, ok := normalizeInvocationIntent(req.Intent)
	if !ok {
		return domain.Invocation{}, apperr.Validation(map[string]string{
			"intent": "intent 只能是 answer、promote_turn 或 create_issue。",
		})
	}
	if err := i.ensureAgent(ctx, req.WorkspaceID, req.AgentID); err != nil {
		return domain.Invocation{}, err
	}
	if _, err := i.Store.IssueByID(ctx, i.Store.Pool, req.WorkspaceID, req.IssueID); err != nil {
		if store.IsNotFound(err) {
			return domain.Invocation{}, apperr.NotFound("issue_not_found", "找不到任务")
		}
		return domain.Invocation{}, apperr.Cause(err)
	}
	if intent == IntentPromoteTurn {
		if req.PromotedTurnID == nil || strings.TrimSpace(*req.PromotedTurnID) == "" {
			return domain.Invocation{}, apperr.Conflict(
				"no_promotable_turn", "当前没有可以接手的回合。",
			)
		}
		if _, err := i.ValidatePromotableTurn(
			ctx, req.WorkspaceID, req.IssueID, *req.PromotedTurnID,
		); err != nil {
			return domain.Invocation{}, err
		}
	}
	if req.SourceRef != "" {
		existing, err := i.Store.InvocationBySource(
			ctx, i.Store.Pool, req.AgentID, req.IssueID, req.Source, req.SourceRef,
		)
		if err == nil {
			return existing, nil
		}
		if !store.IsNotFound(err) {
			return domain.Invocation{}, apperr.Cause(err)
		}
	}

	tx, err := i.Store.Pool.Begin(ctx)
	if err != nil {
		return domain.Invocation{}, apperr.Cause(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	created, err := i.Store.CreateInvocation(ctx, tx, store.InvocationInput{
		WorkspaceID: req.WorkspaceID, IssueID: req.IssueID, AgentID: req.AgentID,
		Source: req.Source, SourceRef: req.SourceRef,
		TriggerEndpointID:   req.TriggerEndpointID,
		ChannelConnectionID: req.ChannelConnectionID,
		ReplyRef:            req.ReplyRef, Prompt: prompt, KnowledgeNote: req.KnowledgeNote,
		Intent: intent, PromotedTurnID: req.PromotedTurnID,
		PromotionStatus: promotionStatusFor(intent), RuntimeID: req.RuntimeID,
		CreatedBy: req.CreatedBy,
	})
	if err != nil {
		if store.IsUniqueViolation(err) {
			if req.SourceRef != "" {
				existing, lookupErr := i.Store.InvocationBySource(
					ctx, i.Store.Pool, req.AgentID, req.IssueID, req.Source, req.SourceRef,
				)
				if lookupErr == nil {
					return existing, nil
				}
			}
			if req.PromotedTurnID != nil {
				return domain.Invocation{}, apperr.Conflict(
					"promotion_exists", "这个回合已经有一次待处理的升级。",
				)
			}
		}
		return domain.Invocation{}, apperr.Cause(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Invocation{}, apperr.Cause(err)
	}
	return created, nil
}

func (i *Invocations) PromotableTurn(
	ctx context.Context, workspaceID, issueID string,
) (domain.Turn, error) {
	turns, err := i.Store.TurnsForIssue(ctx, i.Store.Pool, issueID)
	if err != nil {
		return domain.Turn{}, apperr.Cause(err)
	}
	for _, turn := range turns {
		if turn.State == "ready" && turn.HolderKind == "member" {
			return turn, nil
		}
	}
	return domain.Turn{}, apperr.Conflict("no_promotable_turn", "当前没有可以接手的回合。")
}

func (i *Invocations) ValidatePromotableTurn(
	ctx context.Context, workspaceID, issueID, turnID string,
) (domain.Turn, error) {
	turns, err := i.Store.TurnsForIssue(ctx, i.Store.Pool, issueID)
	if err != nil {
		return domain.Turn{}, apperr.Cause(err)
	}
	for _, turn := range turns {
		if turn.ID != turnID {
			continue
		}
		if turn.State != "ready" || turn.HolderKind != "member" {
			return domain.Turn{}, apperr.Conflict(
				"no_promotable_turn", "当前回合已经不能再接手。",
			)
		}
		return turn, nil
	}
	return domain.Turn{}, apperr.NotFound("turn_not_found", "找不到当前回合。")
}

func (i *Invocations) canPromote(
	ctx context.Context, workspaceID string, issue domain.Issue, turn domain.Turn, actorID string,
) bool {
	if actorID == "" {
		return false
	}
	if issue.CreatedBy == actorID {
		return true
	}
	if turn.HolderKind == "member" && turn.HolderID == actorID {
		return true
	}
	membership, err := i.Store.MembershipFor(ctx, i.Store.Pool, workspaceID, actorID)
	return err == nil && membership.CanManage()
}

func (i *Invocations) ensureAgent(ctx context.Context, workspaceID, agentID string) error {
	agent, err := i.Store.AgentByID(ctx, i.Store.Pool, workspaceID, agentID)
	if err != nil {
		if store.IsNotFound(err) {
			return apperr.Validation(map[string]string{
				"agent_id": "请选择当前工作区启用的智能体。",
			})
		}
		return apperr.Cause(err)
	}
	if !agent.Enabled {
		return apperr.Validation(map[string]string{
			"agent_id": "这个智能体已停用。",
		})
	}
	return nil
}

func (i *Invocations) List(
	ctx context.Context, workspaceID string, filter store.InvocationFilter,
) ([]domain.Invocation, bool, error) {
	if filter.Status != "" &&
		filter.Status != "queued" && filter.Status != "running" &&
		filter.Status != "done" && filter.Status != "failed" &&
		filter.Status != "cancelled" {
		return nil, false, apperr.Validation(map[string]string{
			"status": "status 必须是 queued、running、done、failed 或 cancelled。",
		})
	}
	if filter.Limit <= 0 {
		filter.Limit = 20
	}
	if filter.Limit > 50 {
		filter.Limit = 50
	}
	items, err := i.Store.ListInvocations(ctx, i.Store.Pool, workspaceID, store.InvocationFilter{
		IssueID: filter.IssueID, AgentID: filter.AgentID, Status: filter.Status,
		Limit: filter.Limit + 1, Before: filter.Before,
	})
	if err != nil {
		return nil, false, apperr.Cause(err)
	}
	hasMore := len(items) > filter.Limit
	if hasMore {
		items = items[:filter.Limit]
	}
	return items, hasMore, nil
}

func (i *Invocations) Get(
	ctx context.Context, workspaceID, invocationID string,
) (domain.Invocation, error) {
	invocation, err := i.Store.InvocationByID(ctx, i.Store.Pool, workspaceID, invocationID)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.Invocation{}, apperr.NotFound("invocation_not_found", "找不到这次调用")
		}
		return domain.Invocation{}, apperr.Cause(err)
	}
	return invocation, nil
}

func (i *Invocations) Cancel(
	ctx context.Context, workspaceID, invocationID string,
) (domain.Invocation, error) {
	invocation, err := i.Get(ctx, workspaceID, invocationID)
	if err != nil {
		return domain.Invocation{}, err
	}
	switch invocation.Status {
	case "done", "failed", "cancelled":
		return domain.Invocation{}, apperr.Conflict("invocation_finished", "这次调用已经结束。")
	}
	updated, err := i.Store.RequestInvocationCancel(ctx, i.Store.Pool, workspaceID, invocationID)
	if err != nil {
		return domain.Invocation{}, apperr.Cause(err)
	}
	return updated, nil
}

type MentionWarning struct {
	AgentName string
	Code      string
}

type mentionTarget struct {
	AgentID        string
	Name           string
	MentionEnabled bool
}

func (i *Invocations) MentionAgents(
	ctx context.Context, workspaceID, issueID, commentID, body, actorID string,
) ([]domain.Invocation, []MentionWarning) {
	agents, err := i.Store.ListAgents(ctx, i.Store.Pool, workspaceID)
	if err != nil {
		return nil, []MentionWarning{{Code: "agent_lookup_failed"}}
	}
	targets := make([]mentionTarget, 0, len(agents))
	for _, agent := range agents {
		if !agent.Enabled {
			continue
		}
		targets = append(targets, mentionTarget{
			AgentID: agent.ID, Name: agent.Name, MentionEnabled: agent.MentionEnabled,
		})
	}
	mentioned, warnings := parseMentions(body, targets)
	issue, issueErr := i.Store.IssueByID(ctx, i.Store.Pool, workspaceID, issueID)
	promotable, promotableErr := i.PromotableTurn(ctx, workspaceID, issueID)
	invocations := make([]domain.Invocation, 0, len(mentioned))
	for _, target := range mentioned {
		if !target.MentionEnabled {
			warnings = append(warnings, MentionWarning{AgentName: target.Name, Code: "mentions_disabled"})
			continue
		}
		recent, err := i.Store.CountRecentInvocations(
			ctx, i.Store.Pool, target.AgentID, issueID, time.Now().Add(-mentionWindow),
		)
		if err != nil {
			warnings = append(warnings, MentionWarning{AgentName: target.Name, Code: "rate_limit_check_failed"})
			continue
		}
		if recent >= mentionLimit {
			warnings = append(warnings, MentionWarning{AgentName: target.Name, Code: "rate_limited"})
			continue
		}
		intent := IntentAnswer
		var promotedTurnID *string
		switch mentionCommand(body, target.Name) {
		case "promote_turn":
			if issueErr != nil {
				warnings = append(warnings, MentionWarning{AgentName: target.Name, Code: "issue_not_found"})
				continue
			}
			if promotableErr != nil {
				warnings = append(warnings, MentionWarning{AgentName: target.Name, Code: invocationWarningCode(promotableErr)})
				continue
			}
			if !i.canPromote(ctx, workspaceID, issue, promotable, actorID) {
				warnings = append(warnings, MentionWarning{AgentName: target.Name, Code: "promotion_not_allowed"})
				continue
			}
			intent = IntentPromoteTurn
			promotedTurnID = &promotable.ID
		case "create_issue":
			if issueErr != nil || issue.PlaybookID == nil {
				warnings = append(warnings, MentionWarning{AgentName: target.Name, Code: "playbook_required"})
				continue
			}
			intent = IntentCreateIssue
		}
		createdBy := actorID
		invocation, err := i.Enqueue(ctx, InvocationRequest{
			WorkspaceID: workspaceID, IssueID: issueID, AgentID: target.AgentID,
			Prompt: body, Source: "comment", SourceRef: commentID,
			Intent: intent, PromotedTurnID: promotedTurnID, CreatedBy: &createdBy,
		})
		if err != nil {
			warnings = append(warnings, MentionWarning{
				AgentName: target.Name, Code: invocationWarningCode(err),
			})
			continue
		}
		invocations = append(invocations, invocation)
	}
	return invocations, warnings
}

func mentionCommand(body, name string) string {
	needle := "@" + strings.ToLower(name)
	lower := strings.ToLower(body)
	index := strings.Index(lower, needle)
	if index < 0 {
		return ""
	}
	after := strings.TrimSpace(body[index+len(needle):])
	switch {
	case strings.HasPrefix(after, "接手这一棒"):
		return "promote_turn"
	case strings.HasPrefix(after, "新建任务"):
		return "create_issue"
	case strings.HasPrefix(after, "回答问题"):
		return "answer"
	default:
		return ""
	}
}

func parseMentions(body string, targets []mentionTarget) ([]mentionTarget, []MentionWarning) {
	selected := make([]mentionTarget, 0, maxMentionsPerComment)
	warnings := []MentionWarning{}
	seen := map[string]bool{}
	runes := []rune(body)
	for index := 0; index < len(runes); index++ {
		if runes[index] != '@' {
			continue
		}
		var best *mentionTarget
		for targetIndex := range targets {
			target := &targets[targetIndex]
			name := []rune(target.Name)
			if !hasRunePrefix(runes[index+1:], name) {
				continue
			}
			end := index + 1 + len(name)
			if end < len(runes) && isMentionNameRune(runes[end]) {
				continue
			}
			if best == nil || len([]rune(best.Name)) < len(name) {
				best = target
			}
		}
		if best == nil {
			name := mentionToken(runes[index+1:])
			if name != "" {
				warnings = append(warnings, MentionWarning{AgentName: name, Code: "agent_not_found"})
			}
			continue
		}
		if !seen[best.AgentID] && len(selected) < maxMentionsPerComment {
			seen[best.AgentID] = true
			selected = append(selected, *best)
		}
	}
	return selected, warnings
}

func hasRunePrefix(value, prefix []rune) bool {
	if len(value) < len(prefix) {
		return false
	}
	for index := range prefix {
		if value[index] != prefix[index] {
			return false
		}
	}
	return true
}

func mentionToken(value []rune) string {
	end := 0
	for end < len(value) && isMentionNameRune(value[end]) {
		end++
	}
	return string(value[:end])
}

func isMentionNameRune(value rune) bool {
	return unicode.IsLetter(value) || unicode.IsDigit(value) ||
		value == '_' || value == '-' || value == '.'
}

func invocationWarningCode(err error) string {
	var appErr *apperr.Error
	if errors.As(err, &appErr) && appErr.Code != "" {
		return appErr.Code
	}
	var quota *store.QuotaError
	if errors.As(err, &quota) {
		return "quota_exceeded"
	}
	return "invocation_failed"
}
