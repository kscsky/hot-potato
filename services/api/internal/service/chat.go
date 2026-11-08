package service

import (
	"context"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/store"
)

type Chat struct {
	Store       *store.Store
	Invocations *Invocations
	limiter     *chatRateLimiter
}

func NewChat(st *store.Store, invocations *Invocations) *Chat {
	return &Chat{Store: st, Invocations: invocations, limiter: newChatRateLimiter()}
}

type ChatSessionInput struct {
	Title   string
	IssueID string
}

type ChatSessionPatch struct {
	Title    *string
	Archived *bool
}

type ChatMessageResult struct {
	Message    domain.ChatMessage
	Invocation *domain.Invocation
	Warning    string
}

func (c *Chat) ListSessions(
	ctx context.Context, workspaceID string, includeArchived bool,
) ([]domain.ChatSession, error) {
	sessions, err := c.Store.ListChatSessions(ctx, c.Store.Pool, workspaceID, includeArchived)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	return sessions, nil
}

func (c *Chat) GetSession(
	ctx context.Context, workspaceID, sessionID string,
) (domain.ChatSession, error) {
	session, err := c.Store.ChatSessionByID(ctx, c.Store.Pool, workspaceID, sessionID)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.ChatSession{}, apperr.NotFound("chat_not_found", "找不到会话")
		}
		return domain.ChatSession{}, apperr.Cause(err)
	}
	return session, nil
}

func (c *Chat) CreateSession(
	ctx context.Context, workspaceID, actorID string, input ChatSessionInput,
) (domain.ChatSession, error) {
	title := strings.TrimSpace(input.Title)
	if title == "" {
		return domain.ChatSession{}, apperr.Validation(map[string]string{"title": "请填写会话标题。"})
	}
	if utf8.RuneCountInString(title) > 200 {
		return domain.ChatSession{}, apperr.Validation(map[string]string{"title": "标题最多 200 个字符。"})
	}
	var issuePtr *string
	if issueID := strings.TrimSpace(input.IssueID); issueID != "" {
		if _, err := c.Store.IssueByID(ctx, c.Store.Pool, workspaceID, issueID); err != nil {
			if store.IsNotFound(err) {
				return domain.ChatSession{}, apperr.Validation(map[string]string{
					"issue_id": "请选择当前工作区的任务。",
				})
			}
			return domain.ChatSession{}, apperr.Cause(err)
		}
		issuePtr = &issueID
	}
	session, err := c.Store.CreateChatSession(
		ctx, c.Store.Pool, workspaceID, title, issuePtr, actorID,
	)
	if err != nil {
		return domain.ChatSession{}, apperr.Cause(err)
	}
	return session, nil
}

func (c *Chat) UpdateSession(
	ctx context.Context, workspaceID, sessionID string, patch ChatSessionPatch,
) (domain.ChatSession, error) {
	if _, err := c.GetSession(ctx, workspaceID, sessionID); err != nil {
		return domain.ChatSession{}, err
	}
	var title *string
	if patch.Title != nil {
		value := strings.TrimSpace(*patch.Title)
		if value == "" || utf8.RuneCountInString(value) > 200 {
			return domain.ChatSession{}, apperr.Validation(map[string]string{
				"title": "标题必须在 1 到 200 个字符之间。",
			})
		}
		title = &value
	}
	session, err := c.Store.UpdateChatSession(
		ctx, c.Store.Pool, workspaceID, sessionID, title, patch.Archived,
	)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.ChatSession{}, apperr.NotFound("chat_not_found", "找不到会话")
		}
		return domain.ChatSession{}, apperr.Cause(err)
	}
	return session, nil
}

func (c *Chat) ListMessages(
	ctx context.Context, workspaceID, sessionID string, before *string, limit int,
) ([]domain.ChatMessage, error) {
	if _, err := c.GetSession(ctx, workspaceID, sessionID); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	messages, err := c.Store.ListChatMessages(ctx, c.Store.Pool, sessionID, before, limit)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	return messages, nil
}

func (c *Chat) AddMessage(
	ctx context.Context, workspaceID, sessionID, actorID, body, agentID string,
) (ChatMessageResult, error) {
	session, err := c.GetSession(ctx, workspaceID, sessionID)
	if err != nil {
		return ChatMessageResult{}, err
	}
	body = strings.TrimSpace(body)
	if body == "" || utf8.RuneCountInString(body) > 8000 {
		return ChatMessageResult{}, apperr.Validation(map[string]string{
			"body": "消息不能为空，且最多 8000 个字符。",
		})
	}
	if !c.limiter.allow(sessionID) {
		return ChatMessageResult{}, apperr.New(429, "chat_rate_limited", "消息发送过快，请稍后再试。")
	}
	message, err := c.Store.CreateChatMessage(
		ctx, c.Store.Pool, sessionID, "user", &actorID, body, nil,
	)
	if err != nil {
		return ChatMessageResult{}, apperr.Cause(err)
	}
	result := ChatMessageResult{Message: message}
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		return result, nil
	}
	if session.IssueID == nil {
		result.Warning = "chat_issue_required"
		return result, nil
	}
	if err := ensureEnabledAgent(ctx, c.Store, workspaceID, agentID); err != nil {
		result.Warning = invocationWarningCode(err)
		return result, nil
	}
	invocation, err := c.Invocations.Enqueue(ctx, InvocationRequest{
		WorkspaceID: workspaceID, IssueID: *session.IssueID, AgentID: agentID,
		Prompt: body, Source: "chat", SourceRef: message.ID, CreatedBy: &actorID,
	})
	if err != nil {
		result.Warning = invocationWarningCode(err)
		return result, nil
	}
	result.Invocation = &invocation
	return result, nil
}

func (c *Chat) MessagesAfter(
	ctx context.Context, workspaceID, sessionID string,
	afterTime time.Time, afterID string, limit int,
) ([]domain.ChatMessage, error) {
	if _, err := c.GetSession(ctx, workspaceID, sessionID); err != nil {
		return nil, err
	}
	return c.Store.ChatMessagesAfter(
		ctx, c.Store.Pool, sessionID, afterTime, afterID, limit,
	)
}

func (c *Chat) MarkRead(ctx context.Context, sessionID, userID string) {
	_ = c.Store.MarkChatRead(ctx, c.Store.Pool, sessionID, userID)
}

type chatRateLimiter struct {
	mu      sync.Mutex
	windows map[string][]time.Time
}

func newChatRateLimiter() *chatRateLimiter {
	return &chatRateLimiter{windows: map[string][]time.Time{}}
}

func (l *chatRateLimiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := time.Now().Add(-time.Minute)
	entries := l.windows[key]
	kept := entries[:0]
	for _, entry := range entries {
		if entry.After(cutoff) {
			kept = append(kept, entry)
		}
	}
	if len(kept) >= 20 {
		l.windows[key] = kept
		return false
	}
	l.windows[key] = append(kept, time.Now())
	return true
}
