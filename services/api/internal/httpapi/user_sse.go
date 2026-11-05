package httpapi

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"hotpotato/api/internal/apperr"
)

func (s *Server) handleMyEvents(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		s.writeServiceError(w, r, apperr.New(
			http.StatusInternalServerError, "streaming_unsupported", "当前环境不支持流式响应。",
		))
		return
	}

	events, unsubscribe := s.hub.Subscribe("user:" + user.ID)
	defer unsubscribe()
	if s.metrics != nil {
		s.metrics.SSEConnections.Inc()
		defer s.metrics.SSEConnections.Dec()
	}

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, "retry: 2000\n\n")

	lastID := int64(0)
	rawLast := r.Header.Get("Last-Event-ID")
	if rawLast == "" {
		rawLast = r.URL.Query().Get("last_event_id")
	}
	if rawLast != "" {
		if parsed, err := strconv.ParseInt(rawLast, 10, 64); err == nil && parsed > 0 {
			lastID = parsed
		}
	}
	if lastID > 0 {
		replayed, err := s.store.UserEventsAfter(r.Context(), user.ID, lastID)
		if err != nil {
			s.logger.Error("user sse replay failed", "user_id", user.ID, "error", err)
			return
		}
		for _, event := range replayed {
			if err := writeSSE(w, event.ID, eventEnvelope(event)); err != nil {
				return
			}
			lastID = event.ID
		}
	}

	unread, err := s.notifications.UnreadCount(r.Context(), user.ID, nil)
	if err != nil {
		s.logger.Error("user sse unread count failed", "user_id", user.ID, "error", err)
		return
	}
	if err := writeSSE(w, 0, map[string]any{
		"type":    "snapshot",
		"unread":  unread,
		"user_id": user.ID,
	}); err != nil {
		return
	}
	flusher.Flush()

	heartbeat := time.NewTicker(heartbeatEvery)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case event, ok := <-events:
			if !ok {
				return
			}
			if event.ID <= lastID {
				continue
			}
			envelope := map[string]any{
				"id":          strconv.FormatInt(event.ID, 10),
				"type":        event.Type,
				"issue_id":    event.IssueID,
				"occurred_at": event.CreatedAt.UTC(),
				"payload":     event.Payload,
			}
			if err := writeSSE(w, event.ID, envelope); err != nil {
				return
			}
			lastID = event.ID
			flusher.Flush()
		case <-heartbeat.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}
