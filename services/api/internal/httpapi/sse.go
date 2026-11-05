package httpapi

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/store"
)

const (
	eventRetention = time.Hour
	heartbeatEvery = 15 * time.Second
)

func (s *Server) handleIssueEvents(w http.ResponseWriter, r *http.Request) {
	workspace, ok := workspaceFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, apperr.WorkspaceNotFound())
		return
	}
	issueID := r.PathValue("id")
	if _, err := s.store.IssueByID(r.Context(), s.store.Pool, workspace.ID, issueID); err != nil {
		if store.IsNotFound(err) {
			s.writeServiceError(w, r, apperr.NotFound("issue_not_found", "找不到任务"))
			return
		}
		s.writeServiceError(w, r, apperr.Cause(err))
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		s.writeServiceError(w, r, apperr.New(http.StatusInternalServerError, "streaming_unsupported", "当前环境不支持流式响应。"))
		return
	}

	// Subscribe before taking the snapshot so no live event can fall through a gap.
	events, unsubscribe := s.hub.Subscribe("issue:" + issueID)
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
	flusher.Flush()

	lastID := int64(0)
	rawLast := r.Header.Get("Last-Event-ID")
	if rawLast == "" {
		rawLast = r.URL.Query().Get("last_event_id")
	}
	if rawLast != "" {
		if parsed, err := strconv.ParseInt(rawLast, 10, 64); err == nil && parsed > 0 {
			if event, err := s.store.EventByID(r.Context(), issueID, parsed); err == nil &&
				time.Since(event.CreatedAt) <= eventRetention {
				lastID = parsed
			}
		}
	}

	if lastID == 0 {
		detail, err := s.issues.Get(r.Context(), workspace.ID, issueID)
		if err != nil {
			s.logger.Error("sse snapshot failed", "issue_id", issueID, "error", err)
			return
		}
		latest, err := s.store.LatestEventID(r.Context(), issueID)
		if err != nil {
			s.logger.Error("sse latest event id failed", "issue_id", issueID, "error", err)
			return
		}
		lastID = latest
		snapshot := map[string]any{
			"id":          strconv.FormatInt(latest, 10),
			"type":        "snapshot",
			"issue_id":    issueID,
			"occurred_at": time.Now().UTC(),
			"payload":     toIssueDetailDTO(detail),
		}
		if err := writeSSE(w, latest, snapshot); err != nil {
			return
		}
		flusher.Flush()
	} else {
		replayed, err := s.store.EventsAfter(r.Context(), issueID, lastID)
		if err != nil {
			s.logger.Error("sse replay failed", "issue_id", issueID, "error", err)
			return
		}
		for _, event := range replayed {
			if err := writeSSE(w, event.ID, eventEnvelope(event)); err != nil {
				return
			}
			lastID = event.ID
		}
		flusher.Flush()
	}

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
			if _, err := io.WriteString(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func eventEnvelope(event store.OutboxEvent) map[string]any {
	return map[string]any{
		"id":          strconv.FormatInt(event.ID, 10),
		"type":        event.Type,
		"issue_id":    event.IssueID,
		"occurred_at": event.CreatedAt.UTC(),
		"payload":     event.Payload,
	}
}

func writeSSE(w io.Writer, id int64, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if id > 0 {
		if _, err := fmt.Fprintf(w, "id: %d\n", id); err != nil {
			return err
		}
	}
	_, err = fmt.Fprintf(w, "data: %s\n\n", body)
	return err
}
