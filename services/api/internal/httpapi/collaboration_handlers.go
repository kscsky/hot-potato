package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
)

type commentDTO struct {
	ID              string                 `json:"id"`
	IssueID         string                 `json:"issue_id"`
	AuthorKind      string                 `json:"author_kind"`
	AuthorID        string                 `json:"author_id"`
	AuthorLabel     string                 `json:"author_label"`
	AuthorColor     string                 `json:"author_color"`
	Body            string                 `json:"body"`
	CreatedAt       time.Time              `json:"created_at"`
	EditedAt        *time.Time             `json:"edited_at"`
	DeletedAt       *time.Time             `json:"deleted_at"`
	Invocations     []mentionInvocationDTO `json:"invocations,omitempty"`
	MentionWarnings []mentionWarningDTO    `json:"mention_warnings,omitempty"`
}

type commentsResponse struct {
	Comments   []commentDTO `json:"comments"`
	NextBefore *string      `json:"next_before"`
}

type commentRequest struct {
	Body string `json:"body"`
}

type daemonCommentRequest struct {
	LeaseID string `json:"lease_id"`
	Body    string `json:"body"`
}

type inboxItemDTO struct {
	Kind          string    `json:"kind"`
	IssueID       string    `json:"issue_id"`
	IssueTitle    string    `json:"issue_title"`
	TurnID        string    `json:"turn_id"`
	TurnTitle     string    `json:"turn_title"`
	Position      int       `json:"position"`
	State         string    `json:"state"`
	WaitingReason *string   `json:"waiting_reason"`
	HolderKind    string    `json:"holder_kind"`
	HolderLabel   string    `json:"holder_label"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type inboxResponse struct {
	Items  []inboxItemDTO `json:"items"`
	Counts map[string]int `json:"counts"`
}

type notificationDTO struct {
	ID            string     `json:"id"`
	WorkspaceID   string     `json:"workspace_id"`
	Kind          string     `json:"kind"`
	IssueID       string     `json:"issue_id"`
	CommentID     string     `json:"comment_id"`
	ActorKind     string     `json:"actor_kind"`
	ActorID       string     `json:"actor_id"`
	ActorLabel    string     `json:"actor_label"`
	IssueTitle    string     `json:"issue_title"`
	WorkspaceSlug string     `json:"workspace_slug"`
	ReadAt        *time.Time `json:"read_at"`
	CreatedAt     time.Time  `json:"created_at"`
}

type notificationsResponse struct {
	Notifications []notificationDTO `json:"notifications"`
	Unread        int               `json:"unread"`
}

type readAllResponse struct {
	Updated int `json:"updated"`
}

func toCommentDTO(comment domain.Comment) commentDTO {
	return commentDTO{
		ID: comment.ID, IssueID: comment.IssueID, AuthorKind: comment.AuthorKind,
		AuthorID: comment.AuthorID, AuthorLabel: comment.AuthorLabel,
		AuthorColor: comment.AuthorColor, Body: comment.Body,
		CreatedAt: comment.CreatedAt, EditedAt: comment.EditedAt, DeletedAt: comment.DeletedAt,
	}
}

func toInboxItemDTO(item domain.InboxItem) inboxItemDTO {
	return inboxItemDTO{
		Kind: item.Kind, IssueID: item.IssueID, IssueTitle: item.IssueTitle,
		TurnID: item.TurnID, TurnTitle: item.TurnTitle, Position: item.Position,
		State: item.State, WaitingReason: item.WaitingReason, HolderKind: item.HolderKind,
		HolderLabel: item.HolderLabel, UpdatedAt: item.UpdatedAt,
	}
}

func toNotificationDTO(notification domain.Notification) notificationDTO {
	return notificationDTO{
		ID: notification.ID, WorkspaceID: notification.WorkspaceID, Kind: notification.Kind,
		IssueID: notification.IssueID, CommentID: notification.CommentID,
		ActorKind: notification.ActorKind, ActorID: notification.ActorID,
		ActorLabel: notification.ActorLabel, IssueTitle: notification.IssueTitle,
		WorkspaceSlug: notification.WorkspaceSlug, ReadAt: notification.ReadAt,
		CreatedAt: notification.CreatedAt,
	}
}

func (s *Server) handleListComments(w http.ResponseWriter, r *http.Request) {
	workspace, ok := workspaceFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, apperr.WorkspaceNotFound())
		return
	}
	var before *string
	if raw := strings.TrimSpace(r.URL.Query().Get("before")); raw != "" {
		before = &raw
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	comments, err := s.comments.List(
		r.Context(), workspace.ID, r.PathValue("id"), before, limit,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	items := make([]commentDTO, 0, len(comments))
	for _, comment := range comments {
		items = append(items, toCommentDTO(comment))
	}
	var next *string
	if len(items) == limit && len(items) > 0 {
		id := items[len(items)-1].ID
		next = &id
	}
	writeData(w, http.StatusOK, commentsResponse{Comments: items, NextBefore: next})
}

func (s *Server) handleCreateComment(w http.ResponseWriter, r *http.Request) {
	workspace, actor, ok := s.issueCommandContext(w, r)
	if !ok {
		return
	}
	var req commentRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	comment, err := s.comments.Create(
		r.Context(), workspace.ID, r.PathValue("id"), actor, req.Body,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	view := toCommentDTO(comment)
	if s.invocations != nil {
		invocations, warnings := s.invocations.MentionAgents(
			r.Context(), workspace.ID, comment.IssueID, comment.ID, comment.Body, actor.UserID,
		)
		for _, invocation := range invocations {
			view.Invocations = append(view.Invocations, mentionInvocationDTO{
				ID: invocation.ID, AgentID: invocation.AgentID,
				AgentName: invocation.AgentName, Status: invocation.Status,
			})
		}
		for _, warning := range warnings {
			view.MentionWarnings = append(view.MentionWarnings, mentionWarningDTO{
				AgentName: warning.AgentName, Code: warning.Code,
			})
		}
	}
	writeData(w, http.StatusCreated, view)
}

func (s *Server) handleUpdateComment(w http.ResponseWriter, r *http.Request) {
	workspace, actor, ok := s.issueCommandContext(w, r)
	if !ok {
		return
	}
	var req commentRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	comment, err := s.comments.Update(
		r.Context(), workspace.ID, r.PathValue("id"), r.PathValue("commentID"), actor, req.Body,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toCommentDTO(comment))
}

func (s *Server) handleDeleteComment(w http.ResponseWriter, r *http.Request) {
	workspace, actor, ok := s.issueCommandContext(w, r)
	if !ok {
		return
	}
	if err := s.comments.Delete(
		r.Context(), workspace.ID, r.PathValue("id"), r.PathValue("commentID"), actor,
	); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) handleDaemonComment(w http.ResponseWriter, r *http.Request) {
	runtime, ok := daemonRuntimeFrom(w, r)
	if !ok {
		s.writeServiceError(w, r, invalidDaemonIdentity())
		return
	}
	var req daemonCommentRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	comment, err := s.execution.AgentComment(
		r.Context(), runtime, r.PathValue("runID"), req.LeaseID, req.Body,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, toCommentDTO(comment))
}

func (s *Server) handleInbox(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	items, err := s.inbox.List(
		r.Context(), workspace.ID, membership.UserID, membership.CanManage(),
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	dtos := make([]inboxItemDTO, 0, len(items))
	counts := map[string]int{"review": 0, "mine": 0, "failed": 0, "offline": 0}
	for _, item := range items {
		dtos = append(dtos, toInboxItemDTO(item))
		counts[item.Kind]++
	}
	writeData(w, http.StatusOK, inboxResponse{Items: dtos, Counts: counts})
}

func (s *Server) handleListNotifications(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	workspaceID, ok := s.optionalWorkspaceFilter(w, r, user.ID)
	if !ok {
		return
	}
	unread := r.URL.Query().Get("unread") == "true"
	var before *time.Time
	if raw := strings.TrimSpace(r.URL.Query().Get("before")); raw != "" {
		parsed, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			s.writeServiceError(w, r, apperr.Validation(map[string]string{"before": "时间格式无效。"}))
			return
		}
		before = &parsed
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	notifications, err := s.notifications.List(
		r.Context(), user.ID, workspaceID, unread, before, limit,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	unreadCount, err := s.notifications.UnreadCount(r.Context(), user.ID, workspaceID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	items := make([]notificationDTO, 0, len(notifications))
	for _, notification := range notifications {
		items = append(items, toNotificationDTO(notification))
	}
	writeData(w, http.StatusOK, notificationsResponse{
		Notifications: items, Unread: unreadCount,
	})
}

func (s *Server) handleMarkNotificationRead(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	if err := s.notifications.MarkRead(
		r.Context(), user.ID, r.PathValue("id"),
	); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) handleMarkAllNotificationsRead(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	workspaceID, ok := s.optionalWorkspaceFilter(w, r, user.ID)
	if !ok {
		return
	}
	count, err := s.notifications.MarkAllRead(r.Context(), user.ID, workspaceID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, readAllResponse{Updated: count})
}

func (s *Server) optionalWorkspaceFilter(
	w http.ResponseWriter, r *http.Request, userID string,
) (*string, bool) {
	raw := strings.TrimSpace(r.URL.Query().Get("workspace_id"))
	if raw == "" {
		return nil, true
	}
	workspace, _, err := s.workspaces.FindForUser(r.Context(), raw, userID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return nil, false
	}
	return &workspace.ID, true
}
