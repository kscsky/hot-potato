package service

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"hotpotato/api/internal/store"
)

type PushDispatcher struct {
	Store    *store.Store
	Client   *http.Client
	PushURL  string
	Interval time.Duration
}

func NewPushDispatcher(st *store.Store, pushURL string) *PushDispatcher {
	return &PushDispatcher{
		Store: st, Client: &http.Client{Timeout: 10 * time.Second},
		PushURL: strings.TrimSpace(pushURL), Interval: 2 * time.Second,
	}
}

func (p *PushDispatcher) Run(ctx context.Context, logger *slog.Logger) {
	cursor, err := p.Store.LatestOutboxEventID(ctx)
	if err != nil {
		if logger != nil {
			logger.Warn("push cursor init failed", "error", err)
		}
		cursor = 0
	}
	ticker := time.NewTicker(p.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			next, sent := p.DispatchOnce(ctx, cursor)
			cursor = next
			if sent > 0 && logger != nil {
				logger.Info("push notifications sent", "count", sent)
			}
		}
	}
}

func (p *PushDispatcher) DispatchOnce(ctx context.Context, afterID int64) (int64, int) {
	if p.PushURL == "" {
		return afterID, 0
	}
	events, err := p.Store.EventsAfterGlobalID(ctx, afterID, 100)
	if err != nil {
		return afterID, 0
	}
	cursor := afterID
	sent := 0
	for _, event := range events {
		cursor = event.ID
		if event.Type != "notification.created" || event.UserID == "" {
			continue
		}
		sent += p.dispatchEvent(ctx, event)
	}
	return cursor, sent
}

func (p *PushDispatcher) dispatchEvent(
	ctx context.Context, event store.OutboxEvent,
) int {
	tokens, err := p.Store.ListPushTokens(ctx, p.Store.Pool, event.UserID)
	if err != nil {
		return 0
	}
	if len(tokens) == 0 {
		return 0
	}
	issue, err := p.Store.IssueByID(ctx, p.Store.Pool, event.WorkspaceID, event.IssueID)
	if err != nil {
		return 0
	}
	workspace, err := p.Store.WorkspaceByID(ctx, p.Store.Pool, event.WorkspaceID)
	if err != nil {
		return 0
	}
	kind, _ := event.Payload["kind"].(string)
	title, body := pushCopy(kind, issue.Title)
	sent := 0
	for _, token := range tokens {
		if token.Provider != "expo" {
			continue
		}
		if token.WorkspaceID != nil && *token.WorkspaceID != event.WorkspaceID {
			continue
		}
		claimed, err := p.Store.ClaimPushDelivery(
			ctx, p.Store.Pool, token.ID, event.ID,
		)
		if err != nil || !claimed {
			continue
		}
		message := map[string]any{
			"to": token.Token, "title": title, "body": body,
			"data": map[string]any{
				"type": kind, "issue_id": event.IssueID,
				"workspace_id":    event.WorkspaceID,
				"url":             "/w/" + workspace.Slug + "/issues/" + event.IssueID,
				"notification_id": event.Payload["notification_id"],
			},
			"sound": "default",
		}
		status, deliveryErr := p.sendExpo(ctx, message)
		_ = p.Store.FinishPushDelivery(
			ctx, p.Store.Pool, token.ID, event.ID, status, deliveryErr,
		)
		if status == "failed" && strings.Contains(deliveryErr, "DeviceNotRegistered") {
			_ = p.Store.DeletePushToken(ctx, p.Store.Pool, event.UserID, token.ID)
			continue
		}
		if status == "sent" {
			sent++
		}
	}
	return sent
}

func (p *PushDispatcher) sendExpo(
	ctx context.Context, message map[string]any,
) (string, string) {
	payload, _ := json.Marshal(message)
	req, err := http.NewRequestWithContext(
		ctx, http.MethodPost, p.PushURL, bytes.NewReader(payload),
	)
	if err != nil {
		return "failed", err.Error()
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := p.Client.Do(req)
	if err != nil {
		return "failed", err.Error()
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 256<<10))
	if res.StatusCode >= 400 {
		return "failed", strings.TrimSpace(string(raw))
	}
	var parsed struct {
		Data []struct {
			Status  string `json:"status"`
			Message string `json:"message"`
			Details struct {
				Error string `json:"error"`
			} `json:"details"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil || len(parsed.Data) == 0 {
		return "sent", ""
	}
	item := parsed.Data[0]
	if item.Status == "ok" {
		return "sent", ""
	}
	reason := item.Details.Error
	if reason == "" {
		reason = item.Message
	}
	return "failed", reason
}

func pushCopy(kind, issueTitle string) (string, string) {
	switch kind {
	case "review_ready":
		return "待审核交接", issueTitle + " 有一棒等待审核。"
	case "run_failed":
		return "运行失败", issueTitle + " 的运行失败了。"
	case "comment_created":
		return "新评论", issueTitle + " 有新的讨论。"
	case "turn_assigned":
		return "轮到你接手", issueTitle + " 需要你处理。"
	default:
		return "Hot Potato", issueTitle + " 有新动态。"
	}
}
