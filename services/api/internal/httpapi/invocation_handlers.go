package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/service"
	"hotpotato/api/internal/store"
)

type invocationDTO struct {
	ID              string     `json:"id"`
	WorkspaceID     string     `json:"workspace_id"`
	IssueID         string     `json:"issue_id"`
	AgentID         string     `json:"agent_id"`
	AgentName       string     `json:"agent_name"`
	Source          string     `json:"source"`
	SourceRef       string     `json:"source_ref"`
	Prompt          string     `json:"prompt"`
	Intent          string     `json:"intent"`
	PromotionStatus string     `json:"promotion_status"`
	PromotionError  *string    `json:"promotion_error"`
	PromotedTurnID  *string    `json:"promoted_turn_id"`
	PromotedIssueID *string    `json:"promoted_issue_id"`
	Status          string     `json:"status"`
	RunID           *string    `json:"run_id"`
	ResultCommentID *string    `json:"result_comment_id"`
	ErrorCode       *string    `json:"error_code"`
	ErrorMessage    *string    `json:"error_message"`
	InputTokens     int64      `json:"input_tokens"`
	OutputTokens    int64      `json:"output_tokens"`
	CacheReadTokens int64      `json:"cache_read_tokens"`
	CostUSD         float64    `json:"cost_usd"`
	ToolCalls       int        `json:"tool_calls"`
	UsageReported   bool       `json:"usage_reported"`
	CreatedBy       *string    `json:"created_by"`
	CreatedAt       time.Time  `json:"created_at"`
	FinishedAt      *time.Time `json:"finished_at"`
}

type invocationsResponse struct {
	Invocations []invocationDTO `json:"invocations"`
	NextCursor  *string         `json:"next_cursor"`
}

type triggerEndpointDTO struct {
	ID             string     `json:"id"`
	WorkspaceID    string     `json:"workspace_id"`
	IssueID        string     `json:"issue_id"`
	AgentID        string     `json:"agent_id"`
	AgentName      string     `json:"agent_name"`
	Name           string     `json:"name"`
	TokenPrefix    string     `json:"token_prefix"`
	PromptTemplate string     `json:"prompt_template"`
	Intent         string     `json:"intent"`
	PlaybookID     *string    `json:"playbook_id"`
	ProjectID      *string    `json:"project_id"`
	Enabled        bool       `json:"enabled"`
	CreatedBy      *string    `json:"created_by"`
	CreatedAt      time.Time  `json:"created_at"`
	RevokedAt      *time.Time `json:"revoked_at"`
}

type triggerEndpointsResponse struct {
	Endpoints []triggerEndpointDTO `json:"endpoints"`
}

type createTriggerResponse struct {
	Endpoint triggerEndpointDTO `json:"endpoint"`
	Token    string             `json:"token"`
}

type channelConnectionDTO struct {
	ID                string    `json:"id"`
	WorkspaceID       string    `json:"workspace_id"`
	Provider          string    `json:"provider"`
	ExternalTeamID    string    `json:"external_team_id"`
	ExternalChannelID string    `json:"external_channel_id"`
	DefaultIssueID    *string   `json:"default_issue_id"`
	DefaultAgentID    *string   `json:"default_agent_id"`
	Enabled           bool      `json:"enabled"`
	Status            string    `json:"status"`
	LastError         *string   `json:"last_error"`
	CreatedAt         time.Time `json:"created_at"`
}

type channelsResponse struct {
	Channels []channelConnectionDTO `json:"channels"`
}

func toInvocationDTO(invocation domain.Invocation) invocationDTO {
	var errorCode, errorMessage *string
	if invocation.ErrorCode != "" {
		errorCode = &invocation.ErrorCode
	}
	if invocation.ErrorMessage != "" {
		errorMessage = &invocation.ErrorMessage
	}
	var promotionError *string
	if invocation.PromotionError != "" {
		promotionError = &invocation.PromotionError
	}
	intent := invocation.Intent
	if intent == "" {
		intent = "answer"
	}
	promotionStatus := invocation.PromotionStatus
	if promotionStatus == "" {
		promotionStatus = "none"
	}
	return invocationDTO{
		ID: invocation.ID, WorkspaceID: invocation.WorkspaceID,
		IssueID: invocation.IssueID, AgentID: invocation.AgentID,
		AgentName: invocation.AgentName, Source: invocation.Source,
		SourceRef: invocation.SourceRef, Prompt: invocation.Prompt,
		Intent: intent, PromotionStatus: promotionStatus,
		PromotionError: promotionError, PromotedTurnID: invocation.PromotedTurnID,
		PromotedIssueID: invocation.PromotedIssueID,
		Status:          invocation.Status,
		ResultCommentID: invocation.ResultCommentID,
		ErrorCode:       errorCode, ErrorMessage: errorMessage,
		InputTokens:     invocation.InputTokens,
		OutputTokens:    invocation.OutputTokens,
		CacheReadTokens: invocation.CacheReadTokens,
		CostUSD:         invocation.CostUSD,
		ToolCalls:       invocation.ToolCalls,
		UsageReported:   invocation.UsageReported,
		CreatedBy:       invocation.CreatedBy, CreatedAt: invocation.CreatedAt,
		FinishedAt: invocation.FinishedAt,
	}
}

func toTriggerEndpointDTO(endpoint domain.TriggerEndpoint) triggerEndpointDTO {
	intent := endpoint.Intent
	if intent == "" {
		intent = "answer"
	}
	return triggerEndpointDTO{
		ID: endpoint.ID, WorkspaceID: endpoint.WorkspaceID,
		IssueID: endpoint.IssueID, AgentID: endpoint.AgentID,
		AgentName: endpoint.AgentName, Name: endpoint.Name,
		TokenPrefix: endpoint.TokenPrefix, PromptTemplate: endpoint.PromptTemplate,
		Intent: intent, PlaybookID: endpoint.PlaybookID, ProjectID: endpoint.ProjectID,
		Enabled: endpoint.Enabled, CreatedBy: endpoint.CreatedBy,
		CreatedAt: endpoint.CreatedAt, RevokedAt: endpoint.RevokedAt,
	}
}

func toChannelConnectionDTO(channel domain.ChannelConnection) channelConnectionDTO {
	var lastError *string
	if channel.LastError != "" {
		lastError = &channel.LastError
	}
	return channelConnectionDTO{
		ID: channel.ID, WorkspaceID: channel.WorkspaceID, Provider: channel.Provider,
		ExternalTeamID:    channel.ExternalTeamID,
		ExternalChannelID: channel.ExternalChannelID,
		DefaultIssueID:    channel.DefaultIssueID, DefaultAgentID: channel.DefaultAgentID,
		Enabled: channel.Enabled, Status: channel.Status,
		LastError: lastError, CreatedAt: channel.CreatedAt,
	}
}

func (s *Server) handleListInvocations(w http.ResponseWriter, r *http.Request) {
	workspace, ok := workspaceFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, apperr.WorkspaceNotFound())
		return
	}
	limit := 20
	if raw := r.URL.Query().Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 50 {
			s.writeServiceError(w, r, apperr.BadRequest("invalid_limit", "limit 必须在 1 到 50 之间。"))
			return
		}
		limit = parsed
	}
	var before *store.IssueCursor
	if raw := r.URL.Query().Get("cursor"); raw != "" {
		cursor, err := decodeIssueCursor(raw)
		if err != nil {
			s.writeServiceError(w, r, apperr.BadRequest("invalid_cursor", "分页游标无效。"))
			return
		}
		before = cursor
	}
	items, hasMore, err := s.invocations.List(r.Context(), workspace.ID, store.InvocationFilter{
		IssueID: r.URL.Query().Get("issue_id"),
		AgentID: r.URL.Query().Get("agent_id"),
		Status:  r.URL.Query().Get("status"),
		Limit:   limit, Before: before,
	})
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	views := make([]invocationDTO, 0, len(items))
	for _, item := range items {
		views = append(views, toInvocationDTO(item))
	}
	response := invocationsResponse{Invocations: views}
	if hasMore && len(items) > 0 {
		last := items[len(items)-1]
		cursor := encodeIssueCursor(last.CreatedAt, last.ID)
		response.NextCursor = &cursor
	}
	writeData(w, http.StatusOK, response)
}

func (s *Server) handleListIssueInvocations(w http.ResponseWriter, r *http.Request) {
	workspace, ok := workspaceFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, apperr.WorkspaceNotFound())
		return
	}
	items, _, err := s.invocations.List(r.Context(), workspace.ID, store.InvocationFilter{
		IssueID: r.PathValue("id"),
		Limit:   50,
	})
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	views := make([]invocationDTO, 0, len(items))
	for _, item := range items {
		views = append(views, toInvocationDTO(item))
	}
	writeData(w, http.StatusOK, invocationsResponse{Invocations: views})
}

func (s *Server) handlePromoteInvocation(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	var req struct {
		Intent     string `json:"intent"`
		TurnID     string `json:"turn_id"`
		PlaybookID string `json:"playbook_id"`
		ProjectID  string `json:"project_id"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	user, err := s.store.UserByID(r.Context(), s.store.Pool, membership.UserID)
	if err != nil {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	actor := service.Actor{
		UserID: membership.UserID, DisplayName: user.DisplayName,
		CanManage: membership.CanManage(),
	}
	invocation, err := s.execution.PromoteInvocation(
		r.Context(), workspace.ID, r.PathValue("id"), actor,
		req.Intent, req.TurnID, req.PlaybookID, req.ProjectID,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toInvocationDTO(invocation))
}

func (s *Server) handleGetInvocation(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	invocation, err := s.invocations.Get(r.Context(), workspace.ID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toInvocationDTO(invocation))
}

func (s *Server) handleListInvocationEvents(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	events, err := s.execution.ListInvocationEvents(
		r.Context(), workspace.ID, r.PathValue("id"), after, limit,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	items := make([]invocationEventDTO, 0, len(events))
	next := after
	for _, event := range events {
		items = append(items, toInvocationEventDTO(event))
		next = int64(event.Seq)
	}
	writeData(w, http.StatusOK, invocationEventsResponse{Events: items, NextAfter: next})
}

type invocationEventDTO struct {
	ID        int64          `json:"id"`
	Seq       int            `json:"seq"`
	Kind      string         `json:"kind"`
	Content   string         `json:"content"`
	Payload   map[string]any `json:"payload"`
	CreatedAt time.Time      `json:"created_at"`
}

type invocationEventsResponse struct {
	Events    []invocationEventDTO `json:"events"`
	NextAfter int64                `json:"next_after"`
}

func toInvocationEventDTO(event domain.InvocationEvent) invocationEventDTO {
	payload := event.Payload
	if payload == nil {
		payload = map[string]any{}
	}
	return invocationEventDTO{
		ID: event.ID, Seq: event.Seq, Kind: event.Kind,
		Content: event.Content, Payload: payload, CreatedAt: event.CreatedAt,
	}
}

func (s *Server) handleCancelInvocation(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	invocation, err := s.invocations.Get(r.Context(), workspace.ID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	if (invocation.CreatedBy == nil || *invocation.CreatedBy != membership.UserID) &&
		!requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有发起人或工作区管理员可以取消调用。"))
		return
	}
	updated, err := s.invocations.Cancel(r.Context(), workspace.ID, invocation.ID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toInvocationDTO(updated))
}

func (s *Server) handleListTriggerEndpoints(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以管理触发端点。"))
		return
	}
	items, err := s.triggers.List(r.Context(), workspace.ID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	views := make([]triggerEndpointDTO, 0, len(items))
	for _, item := range items {
		views = append(views, toTriggerEndpointDTO(item))
	}
	writeData(w, http.StatusOK, triggerEndpointsResponse{Endpoints: views})
}

func (s *Server) handleCreateTriggerEndpoint(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以创建触发端点。"))
		return
	}
	var req struct {
		Name           string `json:"name"`
		IssueID        string `json:"issue_id"`
		AgentID        string `json:"agent_id"`
		PromptTemplate string `json:"prompt_template"`
		Intent         string `json:"intent"`
		PlaybookID     string `json:"playbook_id"`
		ProjectID      string `json:"project_id"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	endpoint, token, err := s.triggers.Create(r.Context(), workspace.ID, membership.UserID,
		service.TriggerEndpointInput{
			Name: req.Name, IssueID: req.IssueID, AgentID: req.AgentID,
			PromptTemplate: req.PromptTemplate, Intent: req.Intent,
			PlaybookID: req.PlaybookID, ProjectID: req.ProjectID,
		})
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, createTriggerResponse{
		Endpoint: toTriggerEndpointDTO(endpoint), Token: token,
	})
}

func (s *Server) handleGetTriggerEndpoint(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以查看触发端点。"))
		return
	}
	endpoint, err := s.triggers.Get(r.Context(), workspace.ID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toTriggerEndpointDTO(endpoint))
}

func (s *Server) handleUpdateTriggerEndpoint(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以修改触发端点。"))
		return
	}
	var req struct {
		Name           *string `json:"name"`
		PromptTemplate *string `json:"prompt_template"`
		Intent         *string `json:"intent"`
		PlaybookID     *string `json:"playbook_id"`
		ProjectID      *string `json:"project_id"`
		Enabled        *bool   `json:"enabled"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	endpoint, err := s.triggers.Update(r.Context(), workspace.ID, r.PathValue("id"),
		service.TriggerEndpointPatch{
			Name: req.Name, PromptTemplate: req.PromptTemplate,
			Intent: req.Intent, PlaybookID: req.PlaybookID,
			ProjectID: req.ProjectID, Enabled: req.Enabled,
		})
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toTriggerEndpointDTO(endpoint))
}

func (s *Server) handleDeleteTriggerEndpoint(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以撤销触发端点。"))
		return
	}
	if err := s.triggers.Revoke(r.Context(), workspace.ID, r.PathValue("id")); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) handleTriggerDelivery(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 64*1024+1))
	if err != nil || len(raw) > 64*1024 {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_body", "请求体无效。"))
		return
	}
	var req struct {
		Text           string `json:"text"`
		IdempotencyKey string `json:"idempotency_key"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	invocation, err := s.triggers.Trigger(
		r.Context(), r.PathValue("endpointID"),
		r.Header.Get("X-HotPotato-Timestamp"), r.Header.Get("X-HotPotato-Signature"),
		raw, req.Text, req.IdempotencyKey,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusAccepted, map[string]any{
		"invocation_id": invocation.ID, "status": invocation.Status,
	})
}

func (s *Server) handleListChannels(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以管理频道。"))
		return
	}
	items, err := s.channels.List(r.Context(), workspace.ID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	views := make([]channelConnectionDTO, 0, len(items))
	for _, item := range items {
		views = append(views, toChannelConnectionDTO(item))
	}
	writeData(w, http.StatusOK, channelsResponse{Channels: views})
}

func (s *Server) handleCreateChannel(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以创建频道连接。"))
		return
	}
	var req struct {
		Provider          string `json:"provider"`
		ExternalTeamID    string `json:"external_team_id"`
		ExternalChannelID string `json:"external_channel_id"`
		DefaultIssueID    string `json:"default_issue_id"`
		DefaultAgentID    string `json:"default_agent_id"`
		BotToken          string `json:"bot_token"`
		SigningSecret     string `json:"signing_secret"`
		AppID             string `json:"app_id"`
		AppSecret         string `json:"app_secret"`
		VerificationToken string `json:"verification_token"`
		EncryptKey        string `json:"encrypt_key"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	channel, err := s.channels.Create(r.Context(), workspace.ID, membership.UserID,
		service.ChannelInput{
			Provider: req.Provider, TeamID: req.ExternalTeamID,
			ChannelID:      req.ExternalChannelID,
			DefaultIssueID: req.DefaultIssueID, DefaultAgentID: req.DefaultAgentID,
			BotToken: req.BotToken, SigningSecret: req.SigningSecret,
			AppID: req.AppID, AppSecret: req.AppSecret,
			VerificationToken: req.VerificationToken, EncryptKey: req.EncryptKey,
		})
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, toChannelConnectionDTO(channel))
}

func (s *Server) handleUpdateChannel(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以修改频道连接。"))
		return
	}
	var req struct {
		DefaultIssueID    *string `json:"default_issue_id"`
		DefaultAgentID    *string `json:"default_agent_id"`
		Enabled           *bool   `json:"enabled"`
		BotToken          *string `json:"bot_token"`
		SigningSecret     *string `json:"signing_secret"`
		AppSecret         *string `json:"app_secret"`
		VerificationToken *string `json:"verification_token"`
		EncryptKey        *string `json:"encrypt_key"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	channel, err := s.channels.Update(r.Context(), workspace.ID, r.PathValue("id"),
		service.ChannelPatch{
			DefaultIssueID: req.DefaultIssueID, DefaultAgentID: req.DefaultAgentID,
			Enabled: req.Enabled, BotToken: req.BotToken, SigningSecret: req.SigningSecret,
			AppSecret: req.AppSecret, VerificationToken: req.VerificationToken,
			EncryptKey: req.EncryptKey,
		})
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toChannelConnectionDTO(channel))
}

func (s *Server) handleDeleteChannel(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以断开频道。"))
		return
	}
	if err := s.channels.Delete(r.Context(), workspace.ID, r.PathValue("id")); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) handleTestChannel(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以测试频道。"))
		return
	}
	if err := s.channels.Test(r.Context(), workspace.ID, r.PathValue("id")); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) handleSlackEvents(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_body", "请求体无效。"))
		return
	}
	challenge, err := s.channels.HandleSlack(
		r.Context(), r.Header.Get("X-Slack-Request-Timestamp"),
		r.Header.Get("X-Slack-Signature"), raw,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	if challenge != "" {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"challenge": challenge})
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (s *Server) handleLarkEvents(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	if err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_body", "请求体无效。"))
		return
	}
	challenge, err := s.channels.HandleLark(
		r.Context(), r.Header.Get("X-Lark-Request-Timestamp"),
		r.Header.Get("X-Lark-Request-Nonce"), r.Header.Get("X-Lark-Signature"), raw,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	if challenge != "" {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"challenge": challenge})
		return
	}
	w.WriteHeader(http.StatusOK)
}

// Mention response attachments share the comment payload for backwards
// compatibility with clients that read the comment directly.
type mentionInvocationDTO struct {
	ID        string `json:"id"`
	AgentID   string `json:"agent_id"`
	AgentName string `json:"agent_name"`
	Status    string `json:"status"`
}

type mentionWarningDTO struct {
	AgentName string `json:"agent_name"`
	Code      string `json:"code"`
}
