package httpapi

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/service"
)

type chatSessionDTO struct {
	ID          string     `json:"id"`
	WorkspaceID string     `json:"workspace_id"`
	Title       string     `json:"title"`
	IssueID     *string    `json:"issue_id"`
	ArchivedAt  *time.Time `json:"archived_at"`
	CreatedBy   string     `json:"created_by"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	UnreadCount int        `json:"unread_count"`
}

type chatSessionsResponse struct {
	Sessions []chatSessionDTO `json:"sessions"`
}

type chatMessageDTO struct {
	ID           string    `json:"id"`
	SessionID    string    `json:"session_id"`
	AuthorKind   string    `json:"author_kind"`
	AuthorID     string    `json:"author_id"`
	AuthorLabel  string    `json:"author_label"`
	Body         string    `json:"body"`
	InvocationID *string   `json:"invocation_id"`
	CreatedAt    time.Time `json:"created_at"`
}

type chatMessagesResponse struct {
	Messages   []chatMessageDTO `json:"messages"`
	NextBefore *string          `json:"next_before"`
}

type createChatMessageResponse struct {
	Message        chatMessageDTO `json:"message"`
	Invocation     *invocationDTO `json:"invocation"`
	MentionWarning *string        `json:"warning,omitempty"`
}

func toChatSessionDTO(session domain.ChatSession) chatSessionDTO {
	return chatSessionDTO{
		ID: session.ID, WorkspaceID: session.WorkspaceID, Title: session.Title,
		IssueID: session.IssueID, ArchivedAt: session.ArchivedAt,
		CreatedBy: session.CreatedBy, CreatedAt: session.CreatedAt,
		UpdatedAt: session.UpdatedAt, UnreadCount: session.UnreadCount,
	}
}

func toChatMessageDTO(message domain.ChatMessage) chatMessageDTO {
	return chatMessageDTO{
		ID: message.ID, SessionID: message.SessionID,
		AuthorKind: message.AuthorKind, AuthorID: message.AuthorID,
		AuthorLabel: message.AuthorLabel, Body: message.Body,
		InvocationID: message.InvocationID, CreatedAt: message.CreatedAt,
	}
}

func (s *Server) handleListChats(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	includeArchived := r.URL.Query().Get("include_archived") == "true"
	sessions, err := s.chat.ListSessions(r.Context(), workspace.ID, includeArchived)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	views := make([]chatSessionDTO, 0, len(sessions))
	for _, session := range sessions {
		views = append(views, toChatSessionDTO(session))
	}
	writeData(w, http.StatusOK, chatSessionsResponse{Sessions: views})
}

func (s *Server) handleCreateChat(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if membership.Role == "viewer" {
		s.writeServiceError(w, r, apperr.Forbidden("viewer_read_only", "观察者不能创建会话。"))
		return
	}
	var req struct {
		Title   string `json:"title"`
		IssueID string `json:"issue_id"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	session, err := s.chat.CreateSession(r.Context(), workspace.ID, membership.UserID,
		service.ChatSessionInput{Title: req.Title, IssueID: req.IssueID})
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, toChatSessionDTO(session))
}

func (s *Server) handleGetChat(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	session, err := s.chat.GetSession(r.Context(), workspace.ID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toChatSessionDTO(session))
}

func (s *Server) handleUpdateChat(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	session, err := s.chat.GetSession(r.Context(), workspace.ID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	if session.CreatedBy != membership.UserID && !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有创建者或工作区管理员可以修改会话。"))
		return
	}
	var req struct {
		Title    *string `json:"title"`
		Archived *bool   `json:"archived"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	updated, err := s.chat.UpdateSession(r.Context(), workspace.ID, session.ID,
		service.ChatSessionPatch{Title: req.Title, Archived: req.Archived})
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toChatSessionDTO(updated))
}

func (s *Server) handleListChatMessages(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	var before *string
	if raw := r.URL.Query().Get("before"); raw != "" {
		before = &raw
	}
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 100 {
			s.writeServiceError(w, r, apperr.BadRequest("invalid_limit", "limit 必须在 1 到 100 之间。"))
			return
		}
		limit = parsed
	}
	messages, err := s.chat.ListMessages(
		r.Context(), workspace.ID, r.PathValue("id"), before, limit,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	views := make([]chatMessageDTO, 0, len(messages))
	for _, message := range messages {
		views = append(views, toChatMessageDTO(message))
	}
	var next *string
	if len(messages) == limit && len(messages) > 0 {
		id := messages[len(messages)-1].ID
		next = &id
	}
	writeData(w, http.StatusOK, chatMessagesResponse{Messages: views, NextBefore: next})
}

func (s *Server) handleChatEvents(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	session, err := s.chat.GetSession(r.Context(), workspace.ID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		s.writeServiceError(w, r, apperr.New(500, "streaming_unsupported", "当前环境不支持流式响应。"))
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, "retry: 2000\n\n")
	flusher.Flush()

	lastTime := time.Now()
	lastID := "00000000-0000-0000-0000-000000000000"
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-heartbeat.C:
			_, _ = io.WriteString(w, ": keepalive\n\n")
			flusher.Flush()
		case <-ticker.C:
			messages, err := s.chat.MessagesAfter(
				r.Context(), workspace.ID, session.ID, lastTime, lastID, 50,
			)
			if err != nil {
				continue
			}
			for _, message := range messages {
				payload, err := json.Marshal(toChatMessageDTO(message))
				if err != nil {
					continue
				}
				_, _ = fmt.Fprintf(w, "id: %s\nevent: message\ndata: %s\n\n",
					message.ID, payload)
				lastTime = message.CreatedAt
				lastID = message.ID
			}
			if len(messages) > 0 {
				flusher.Flush()
			}
		}
	}
}

func (s *Server) handleCreateChatMessage(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if membership.Role == "viewer" {
		s.writeServiceError(w, r, apperr.Forbidden("viewer_read_only", "观察者不能发送消息。"))
		return
	}
	var req struct {
		Body    string `json:"body"`
		AgentID string `json:"agent_id"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	if req.AgentID != "" && s.saas != nil {
		if err := s.saas.CheckWorkspaceEntitlement(
			r.Context(), workspace.ID, "run",
		); err != nil {
			s.writeServiceError(w, r, err)
			return
		}
	}
	result, err := s.chat.AddMessage(
		r.Context(), workspace.ID, r.PathValue("id"),
		membership.UserID, req.Body, req.AgentID,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	response := createChatMessageResponse{
		Message: toChatMessageDTO(result.Message),
	}
	if result.Invocation != nil {
		view := toInvocationDTO(*result.Invocation)
		response.Invocation = &view
	}
	if result.Warning != "" {
		response.MentionWarning = &result.Warning
	}
	writeData(w, http.StatusCreated, response)
}
