package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/service"
)

type daemonHeartbeatRequest struct {
	Version         string            `json:"version"`
	Capabilities    map[string]bool   `json:"capabilities"`
	Adapters        []string          `json:"adapters"`
	AdapterVersions map[string]string `json:"adapter_versions"`
	SandboxKind     string            `json:"sandbox_kind"`
	SandboxRef      string            `json:"sandbox_ref"`
	// Repositories maps repository ID → daemon-local path, from the daemon's
	// explicit bindings. nil means "old daemon, keep existing mappings".
	Repositories map[string]string `json:"repositories"`
}

type daemonHeartbeatResponse struct {
	RuntimeID   string    `json:"runtime_id"`
	Name        string    `json:"name"`
	Reactivated int       `json:"reactivated"`
	ServerTime  time.Time `json:"server_time"`
}

type daemonPreviousHandoff struct {
	Summary       string                   `json:"summary"`
	NextBrief     string                   `json:"next_brief"`
	OpenQuestions []string                 `json:"open_questions"`
	Contract      *service.HandoffContract `json:"contract,omitempty"`
	RunID         string                   `json:"run_id,omitempty"`
}

// daemonPreviousHandoffFrom 把已验收交接转成下发给 daemon 的接力上下文：
// 附上交契（v2）和产出它的成功运行 id（daemon 用它定位上一棒运行目录，
// 把小型文档类交付物全文注入下一棒提示词）。契约或运行目录缺失时降级为
// v1 三字段，老 daemon 不受影响。
func (s *Server) daemonPreviousHandoffFrom(
	ctx context.Context, previous *domain.Handoff,
) *daemonPreviousHandoff {
	out := &daemonPreviousHandoff{
		Summary: previous.Summary, NextBrief: previous.NextBrief,
		OpenQuestions: previous.OpenQuestions,
	}
	if len(previous.Contract) > 0 {
		var contract service.HandoffContract
		if json.Unmarshal(previous.Contract, &contract) == nil && !contract.IsZero() {
			// 带上信封，daemon 注入下一棒提示词时连同血缘一起进入上下文。
			contract.HydrateEnvelope(
				previous.ID, "", previous.TurnID,
				service.HandoffParty{Kind: previous.AuthorKind, ID: previous.AuthorID},
				nil, previous.CreatedAt,
			)
			out.Contract = &contract
		}
	}
	if runID, err := s.store.LatestSucceededRunIDForTurn(ctx, s.store.Pool, previous.TurnID); err == nil {
		out.RunID = runID
	}
	return out
}

type daemonRepository struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Kind       string `json:"kind,omitempty"`
	Mode       string `json:"mode"`
	BaseBranch string `json:"base_branch"`
	Branch     string `json:"branch"`
	Baseline   string `json:"baseline"`
}

type daemonResume struct {
	FromRunID string         `json:"from_run_id"`
	Mode      string         `json:"mode"`
	Context   map[string]any `json:"context"`
}

type daemonClaimResponse struct {
	Mode            string                   `json:"mode"`
	RunID           string                   `json:"run_id"`
	WorkspaceID     string                   `json:"workspace_id"`
	LeaseID         string                   `json:"lease_id"`
	LeaseExpiresAt  time.Time                `json:"lease_expires_at"`
	Attempt         int                      `json:"attempt"`
	MaxAttempts     int                      `json:"max_attempts"`
	HasNext         bool                     `json:"has_next"`
	Issue           daemonIssue              `json:"issue"`
	Turn            daemonTurn               `json:"turn"`
	Agent           daemonAgent              `json:"agent"`
	Runtime         daemonRuntime            `json:"runtime"`
	KnowledgeNote   string                   `json:"knowledge_note"`
	SkillsNote      string                   `json:"skills_note"`
	Repository      *daemonRepository        `json:"repository"`
	PreviousHandoff *daemonPreviousHandoff   `json:"previous_handoff"`
	Resume          *daemonResume            `json:"resume,omitempty"`
	TriggerComment  *daemonRunContextComment `json:"trigger_comment,omitempty"`
	Clarification   json.RawMessage          `json:"clarification,omitempty"`
	Intent          string                   `json:"intent,omitempty"`
	InvocationID    *string                  `json:"invocation_id"`
	Prompt          string                   `json:"prompt"`
	MCPServers      []daemonMCPConfig        `json:"mcp_servers,omitempty"`
	MCPProbe        *daemonMCPProbe          `json:"mcp_probe,omitempty"`
}

type daemonMCPConfig struct {
	ServerID     string            `json:"server_id"`
	Name         string            `json:"name"`
	Transport    string            `json:"transport"`
	Command      string            `json:"command"`
	URL          string            `json:"url"`
	Env          map[string]string `json:"env"`
	Headers      map[string]string `json:"headers"`
	AllowedTools []string          `json:"allowed_tools,omitempty"`
}

type daemonMCPProbe struct {
	JobID     string            `json:"job_id"`
	ServerID  string            `json:"server_id"`
	Transport string            `json:"transport"`
	Command   string            `json:"command"`
	URL       string            `json:"url"`
	Env       map[string]string `json:"env"`
	Headers   map[string]string `json:"headers"`
}

type daemonRunContextComment struct {
	Author    string    `json:"author"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}

type daemonRunContextResponse struct {
	Issue           daemonIssue               `json:"issue"`
	Turn            daemonTurn                `json:"turn"`
	PreviousSummary string                    `json:"previous_summary"`
	Comments        []daemonRunContextComment `json:"comments"`
}

type daemonIssue struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

type daemonTurn struct {
	ID       string `json:"id"`
	Position int    `json:"position"`
	Title    string `json:"title"`
	Brief    string `json:"brief"`
}

type daemonAgent struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Instructions string `json:"instructions"`
	AdapterID    string `json:"adapter_id"`
	// Model is the adapter-specific model override; empty keeps the CLI default.
	Model string `json:"model"`
	// TurnTimeoutMinutes overrides the daemon run timeout when > 0.
	TurnTimeoutMinutes int `json:"turn_timeout_minutes"`
}

type daemonRuntime struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type daemonRunHeartbeatRequest struct {
	LeaseID     string `json:"lease_id"`
	SandboxKind string `json:"sandbox_kind"`
	SandboxRef  string `json:"sandbox_ref"`
}

type daemonRunHeartbeatResponse struct {
	CancelRequested bool      `json:"cancel_requested"`
	LeaseExpiresAt  time.Time `json:"lease_expires_at"`
}

type daemonEventInput struct {
	Seq     int            `json:"seq"`
	Kind    string         `json:"kind"`
	Content string         `json:"content"`
	Payload map[string]any `json:"payload"`
}

type daemonEventsRequest struct {
	LeaseID string             `json:"lease_id"`
	Events  []daemonEventInput `json:"events"`
}

type daemonEventsResponse struct {
	Accepted int `json:"accepted"`
}

type daemonCompleteRequest struct {
	LeaseID string `json:"lease_id"`
	Result  struct {
		Delivered          string                    `json:"delivered"`
		Summary            string                    `json:"summary"`
		NextBrief          string                    `json:"next_brief"`
		OpenQuestions      []string                  `json:"open_questions"`
		Citations          []string                  `json:"citations"`
		Status             string                    `json:"status"`
		BlockedBy          string                    `json:"blocked_by"`
		Confidence         string                    `json:"confidence"`
		Artifacts          []service.HandoffArtifact `json:"artifacts"`
		ProcessFiles       []service.HandoffArtifact `json:"process_files"`
		Checks             []service.HandoffCheck    `json:"checks"`
		InputTokens        int64                     `json:"input_tokens"`
		OutputTokens       int64                     `json:"output_tokens"`
		CacheReadTokens    int64                     `json:"cache_read_tokens"`
		CostUSD            float64                   `json:"cost_usd"`
		ToolCalls          int                       `json:"tool_calls"`
		RepositoryBranch   string                    `json:"repository_branch"`
		RepositoryBaseline string                    `json:"repository_baseline"`
		RepositoryHead     string                    `json:"repository_head"`
	} `json:"result"`
}

type daemonFailRequest struct {
	LeaseID            string `json:"lease_id"`
	ErrorCode          string `json:"error_code"`
	ErrorMessage       string `json:"error_message"`
	Outcome            string `json:"outcome"`
	RepositoryBranch   string `json:"repository_branch"`
	RepositoryBaseline string `json:"repository_baseline"`
	RepositoryHead     string `json:"repository_head"`
	FailureClass       string `json:"failure_class"`
	FailureSubtype     string `json:"failure_subtype"`
	FailureExcerpt     string `json:"failure_excerpt"`
}

type daemonStatusResponse struct {
	Status string `json:"status"`
}

func (s *Server) daemonAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := ""
		if header := r.Header.Get("Authorization"); strings.HasPrefix(header, "Bearer ") {
			token = strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
		}
		runtime, err := s.runtimes.Authenticate(r.Context(), token)
		if err != nil {
			s.writeServiceError(w, r, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(withRuntime(r.Context(), runtime)))
	})
}

func daemonRuntimeFrom(w http.ResponseWriter, r *http.Request) (domain.Runtime, bool) {
	runtime, ok := runtimeFrom(r.Context())
	if !ok {
		return domain.Runtime{}, false
	}
	return runtime, true
}

func (s *Server) handleDaemonHeartbeat(w http.ResponseWriter, r *http.Request) {
	runtime, ok := daemonRuntimeFrom(w, r)
	if !ok {
		s.writeServiceError(w, r, invalidDaemonIdentity())
		return
	}
	var req daemonHeartbeatRequest
	if err := decodeOptionalJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	reactivated, err := s.execution.Heartbeat(
		r.Context(), runtime, req.Version, req.Capabilities, req.Adapters,
		req.AdapterVersions, req.SandboxKind, req.SandboxRef, req.Repositories,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, daemonHeartbeatResponse{
		RuntimeID: runtime.ID, Name: runtime.Name,
		Reactivated: reactivated, ServerTime: time.Now().UTC(),
	})
}

// handleDaemonRepositories lists the runtime's workspace repositories so the
// daemon's local binding page can offer a "待绑定" list.
func (s *Server) handleDaemonRepositories(w http.ResponseWriter, r *http.Request) {
	runtime, ok := daemonRuntimeFrom(w, r)
	if !ok {
		s.writeServiceError(w, r, invalidDaemonIdentity())
		return
	}
	repositories, err := s.repositories.List(r.Context(), runtime.WorkspaceID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	items := make([]repositoryDTO, 0, len(repositories))
	for _, repository := range repositories {
		items = append(items, toRepositoryDTO(repository))
	}
	writeData(w, http.StatusOK, repositoriesResponse{Repositories: items})
}

// handleDaemonRepositoryKind 让 daemon 在绑定流程里同步位置类型：
// 用户选了普通目录时把位置从 git 降级为 workdir（或绑到 git 仓库后升回）。
func (s *Server) handleDaemonRepositoryKind(w http.ResponseWriter, r *http.Request) {
	runtime, ok := daemonRuntimeFrom(w, r)
	if !ok {
		s.writeServiceError(w, r, invalidDaemonIdentity())
		return
	}
	var req struct {
		Kind string `json:"kind"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	repository, err := s.repositories.SetKind(r.Context(), runtime.WorkspaceID, r.PathValue("id"), req.Kind)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toRepositoryDTO(repository))
}

func (s *Server) handleDaemonClaim(w http.ResponseWriter, r *http.Request) {
	runtime, ok := daemonRuntimeFrom(w, r)
	if !ok {
		s.writeServiceError(w, r, invalidDaemonIdentity())
		return
	}
	wait := 25 * time.Second
	if raw := r.URL.Query().Get("wait"); raw != "" {
		if parsed, err := time.ParseDuration(raw); err == nil && parsed > 0 {
			wait = parsed
		}
	}
	if wait > 30*time.Second {
		wait = 30 * time.Second
	}
	deadline := time.Now().Add(wait)
	for {
		runCtx, previous, err := s.execution.Claim(r.Context(), runtime)
		if err != nil {
			s.writeServiceError(w, r, err)
			return
		}
		if runCtx != nil {
			response := daemonClaimResponse{
				Mode:  "turn",
				RunID: runCtx.RunID, WorkspaceID: runCtx.WorkspaceID, LeaseID: runCtx.LeaseID,
				LeaseExpiresAt: runCtx.LeaseExpiresAt,
				Attempt:        runCtx.Attempt, MaxAttempts: runCtx.MaxAttempts,
				HasNext: runCtx.HasNext,
				Issue: daemonIssue{
					ID: runCtx.IssueID, Title: runCtx.IssueTitle,
					Description: runCtx.IssueDescription,
				},
				Turn: daemonTurn{
					ID: runCtx.TurnID, Position: runCtx.TurnPosition,
					Title: runCtx.TurnTitle, Brief: runCtx.TurnBrief,
				},
				Agent: daemonAgent{
					ID: runCtx.AgentID, Name: runCtx.AgentName,
					Instructions:       runCtx.AgentInstructions,
					AdapterID:          runCtx.AgentAdapterID,
					Model:              runCtx.AgentModel,
					TurnTimeoutMinutes: runCtx.AgentTimeoutMinutes,
				},
				Runtime:       daemonRuntime{ID: runtime.ID, Name: runCtx.RuntimeName},
				KnowledgeNote: runCtx.KnowledgeNote,
				SkillsNote:    runCtx.SkillsNote,
			}
			if runCtx.RepositoryID != nil {
				response.Repository = &daemonRepository{
					ID: *runCtx.RepositoryID, Name: runCtx.RepositoryName,
					Kind: runCtx.RepositoryKind,
					Mode: runCtx.RepositoryMode, BaseBranch: runCtx.RepositoryBaseBranch,
					Branch: runCtx.RepositoryBranch, Baseline: runCtx.RepositoryBaseline,
				}
			}
			if previous != nil {
				response.PreviousHandoff = s.daemonPreviousHandoffFrom(r.Context(), previous)
			}
			if runCtx.ResumeMode != "" {
				resume := daemonResume{
					Mode: runCtx.ResumeMode, Context: runCtx.RetryContext,
				}
				if resume.Context == nil {
					resume.Context = map[string]any{}
				}
				if runCtx.ResumeFromRunID != nil {
					resume.FromRunID = *runCtx.ResumeFromRunID
				}
				response.Resume = &resume
			}
			if raw, err := s.store.TurnClarification(
				r.Context(), s.store.Pool, runCtx.WorkspaceID, runCtx.IssueID, runCtx.TurnID,
			); err == nil && len(raw) > 0 {
				var state struct {
					Status string `json:"status"`
				}
				if json.Unmarshal(raw, &state) == nil && state.Status == "confirmed" {
					response.Clarification = json.RawMessage(raw)
				}
			}
			response.MCPServers = s.daemonMCPConfigs(r, runCtx.WorkspaceID, runCtx.AgentID, false)
			writeData(w, http.StatusOK, response)
			return
		}
		invocation, err := s.execution.ClaimInvocation(r.Context(), runtime)
		if err != nil {
			s.writeServiceError(w, r, err)
			return
		}
		if invocation != nil {
			invocationID := invocation.InvocationID
			response := daemonClaimResponse{
				Mode: "invocation", InvocationID: &invocationID,
				WorkspaceID: invocation.WorkspaceID, LeaseID: invocation.LeaseID,
				LeaseExpiresAt: invocation.LeaseExpiresAt,
				Issue: daemonIssue{
					ID: invocation.IssueID, Title: invocation.IssueTitle,
					Description: invocation.IssueDescription,
				},
				Agent: daemonAgent{
					ID: invocation.AgentID, Name: invocation.AgentName,
					Instructions:       invocation.AgentInstructions,
					AdapterID:          invocation.AdapterID,
					Model:              invocation.AgentModel,
					TurnTimeoutMinutes: invocation.AgentTimeout,
				},
				Runtime: daemonRuntime{ID: runtime.ID, Name: runtime.Name},
				Prompt:  invocation.Prompt, KnowledgeNote: invocation.KnowledgeNote,
				Intent: invocation.Intent,
			}
			if invocation.Intent == "clarify" {
				turnID, raw, err := s.store.TurnClarificationByInvocation(
					r.Context(), s.store.Pool,
					invocation.WorkspaceID, invocation.IssueID, invocationID,
				)
				if err == nil && len(raw) > 0 {
					response.Clarification = json.RawMessage(raw)
					if turn, turnErr := s.store.TurnByID(
						r.Context(), s.store.Pool, invocation.IssueID, turnID,
					); turnErr == nil {
						response.Turn = daemonTurn{
							ID: turn.ID, Position: turn.Position,
							Title: turn.Title, Brief: turn.Brief,
						}
						if previous, handoffErr := s.store.LatestAcceptedHandoffBeforePosition(
							r.Context(), s.store.Pool, invocation.IssueID, turn.Position,
						); handoffErr == nil && previous != nil {
							response.PreviousHandoff = s.daemonPreviousHandoffFrom(r.Context(), previous)
						}
					}
				}
			}
			if invocation.Source == "comment" && invocation.SourceRef != "" {
				if comment, err := s.store.CommentByID(
					r.Context(), s.store.Pool,
					invocation.WorkspaceID, invocation.IssueID, invocation.SourceRef,
				); err == nil {
					response.TriggerComment = &daemonRunContextComment{
						Author: comment.AuthorLabel, Body: comment.Body,
						CreatedAt: comment.CreatedAt,
					}
				}
			}
			response.MCPServers = s.daemonMCPConfigs(r, invocation.WorkspaceID, invocation.AgentID, invocation.Intent == "clarify")
			writeData(w, http.StatusOK, response)
			return
		}
		if s.mcp != nil && runtime.Capabilities["mcp"] {
			probe, err := s.store.ClaimMCPProbe(r.Context(), runtime)
			if err != nil {
				s.writeServiceError(w, r, err)
				return
			}
			if probe != nil {
				env, err := s.mcp.DecryptMap(probe.EnvCiphertext)
				if err != nil {
					s.writeServiceError(w, r, apperr.Internal())
					return
				}
				headers, err := s.mcp.DecryptMap(probe.HeadersCiphertext)
				if err != nil {
					s.writeServiceError(w, r, apperr.Internal())
					return
				}
				writeData(w, http.StatusOK, daemonClaimResponse{
					Mode: "mcp_probe", WorkspaceID: probe.Job.WorkspaceID,
					LeaseID: probe.Job.LeaseID,
					MCPProbe: &daemonMCPProbe{
						JobID: probe.Job.ID, ServerID: probe.Job.MCPServerID,
						Transport: probe.Transport, Command: probe.Command,
						URL: probe.URL, Env: env, Headers: headers,
					},
				})
				return
			}
		}
		if time.Now().After(deadline) {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func (s *Server) handleDaemonRunContext(w http.ResponseWriter, r *http.Request) {
	runtime, ok := daemonRuntimeFrom(w, r)
	if !ok {
		s.writeServiceError(w, r, invalidDaemonIdentity())
		return
	}
	leaseID := strings.TrimSpace(r.URL.Query().Get("lease_id"))
	if leaseID == "" {
		s.writeServiceError(w, r, apperr.Validation(map[string]string{
			"lease_id": "缺少 lease_id。",
		}))
		return
	}
	view, err := s.execution.ContextForRun(
		r.Context(), runtime, r.PathValue("runID"), leaseID,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	comments := make([]daemonRunContextComment, 0, len(view.Comments))
	for _, comment := range view.Comments {
		comments = append(comments, daemonRunContextComment{
			Author: comment.AuthorLabel, Body: comment.Body, CreatedAt: comment.CreatedAt,
		})
	}
	writeData(w, http.StatusOK, daemonRunContextResponse{
		Issue: daemonIssue{
			ID: view.IssueID, Title: view.IssueTitle, Description: view.IssueDescription,
		},
		Turn: daemonTurn{
			ID: view.TurnID, Title: view.TurnTitle, Brief: view.TurnBrief,
			Position: view.TurnPosition,
		},
		PreviousSummary: view.PreviousSummary,
		Comments:        comments,
	})
}

func (s *Server) handleDaemonRunHeartbeat(w http.ResponseWriter, r *http.Request) {
	runtime, ok := daemonRuntimeFrom(w, r)
	if !ok {
		s.writeServiceError(w, r, invalidDaemonIdentity())
		return
	}
	var req daemonRunHeartbeatRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	cancelRequested, expiresAt, err := s.execution.RunHeartbeat(
		r.Context(), runtime, r.PathValue("runID"), req.LeaseID,
		req.SandboxKind, req.SandboxRef,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, daemonRunHeartbeatResponse{
		CancelRequested: cancelRequested, LeaseExpiresAt: expiresAt,
	})
}

func (s *Server) handleDaemonEvents(w http.ResponseWriter, r *http.Request) {
	runtime, ok := daemonRuntimeFrom(w, r)
	if !ok {
		s.writeServiceError(w, r, invalidDaemonIdentity())
		return
	}
	var req daemonEventsRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	inputs := make([]service.RunEventInput, 0, len(req.Events))
	for _, event := range req.Events {
		inputs = append(inputs, service.RunEventInput{
			Seq: event.Seq, Kind: event.Kind,
			Content: event.Content, Payload: event.Payload,
		})
	}
	accepted, err := s.execution.AppendEvents(
		r.Context(), runtime, r.PathValue("runID"), req.LeaseID, inputs,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, daemonEventsResponse{Accepted: accepted})
}

func (s *Server) handleDaemonComplete(w http.ResponseWriter, r *http.Request) {
	runtime, ok := daemonRuntimeFrom(w, r)
	if !ok {
		s.writeServiceError(w, r, invalidDaemonIdentity())
		return
	}
	var req daemonCompleteRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	if err := s.execution.Complete(
		r.Context(), runtime, r.PathValue("runID"), req.LeaseID,
		service.CompleteInput{
			Delivered: req.Result.Delivered, Summary: req.Result.Summary,
			NextBrief: req.Result.NextBrief, OpenQuestions: req.Result.OpenQuestions,
			Citations: req.Result.Citations,
			Contract: service.HandoffContract{
				Status:       req.Result.Status,
				BlockedBy:    req.Result.BlockedBy,
				Confidence:   req.Result.Confidence,
				Artifacts:    req.Result.Artifacts,
				ProcessFiles: req.Result.ProcessFiles,
				Checks:       req.Result.Checks,
			},
			InputTokens:        req.Result.InputTokens,
			OutputTokens:       req.Result.OutputTokens,
			CacheReadTokens:    req.Result.CacheReadTokens,
			CostUSD:            req.Result.CostUSD,
			ToolCalls:          req.Result.ToolCalls,
			RepositoryBranch:   req.Result.RepositoryBranch,
			RepositoryBaseline: req.Result.RepositoryBaseline,
			RepositoryHead:     req.Result.RepositoryHead,
		},
	); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, daemonStatusResponse{Status: "succeeded"})
}

func (s *Server) handleDaemonFail(w http.ResponseWriter, r *http.Request) {
	runtime, ok := daemonRuntimeFrom(w, r)
	if !ok {
		s.writeServiceError(w, r, invalidDaemonIdentity())
		return
	}
	var req daemonFailRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	if err := s.execution.Fail(
		r.Context(), runtime, r.PathValue("runID"), req.LeaseID,
		service.FailInput{
			Code: req.ErrorCode, Message: req.ErrorMessage, Outcome: req.Outcome,
			FailureClass: req.FailureClass, FailureSubtype: req.FailureSubtype,
			FailureExcerpt: req.FailureExcerpt,
		},
	); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, daemonStatusResponse{Status: "failed"})
}

type daemonInvocationCompleteRequest struct {
	LeaseID string `json:"lease_id"`
	Result  struct {
		Delivered       string          `json:"delivered"`
		Summary         string          `json:"summary"`
		NextBrief       string          `json:"next_brief"`
		OpenQuestions   []string        `json:"open_questions"`
		Citations       []string        `json:"citations"`
		Clarify         json.RawMessage `json:"clarify,omitempty"`
		InputTokens     int64           `json:"input_tokens"`
		OutputTokens    int64           `json:"output_tokens"`
		CacheReadTokens int64           `json:"cache_read_tokens"`
		CostUSD         float64         `json:"cost_usd"`
		ToolCalls       int             `json:"tool_calls"`
	} `json:"result"`
}

func (s *Server) handleDaemonInvocationEvents(w http.ResponseWriter, r *http.Request) {
	runtime, ok := daemonRuntimeFrom(w, r)
	if !ok {
		s.writeServiceError(w, r, invalidDaemonIdentity())
		return
	}
	var req daemonEventsRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	inputs := make([]service.RunEventInput, 0, len(req.Events))
	for _, event := range req.Events {
		inputs = append(inputs, service.RunEventInput{
			Seq: event.Seq, Kind: event.Kind,
			Content: event.Content, Payload: event.Payload,
		})
	}
	accepted, err := s.execution.AppendInvocationEvents(
		r.Context(), runtime, r.PathValue("invocationID"), req.LeaseID, inputs,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, daemonEventsResponse{Accepted: accepted})
}

type daemonInvocationFailRequest struct {
	LeaseID        string `json:"lease_id"`
	ErrorCode      string `json:"error_code"`
	ErrorMessage   string `json:"error_message"`
	Outcome        string `json:"outcome"`
	FailureClass   string `json:"failure_class"`
	FailureSubtype string `json:"failure_subtype"`
}

func (s *Server) handleDaemonInvocationHeartbeat(w http.ResponseWriter, r *http.Request) {
	runtime, ok := daemonRuntimeFrom(w, r)
	if !ok {
		s.writeServiceError(w, r, invalidDaemonIdentity())
		return
	}
	var req daemonRunHeartbeatRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	cancelRequested, expiresAt, err := s.execution.InvocationHeartbeat(
		r.Context(), runtime, r.PathValue("invocationID"), req.LeaseID,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, daemonRunHeartbeatResponse{
		CancelRequested: cancelRequested, LeaseExpiresAt: expiresAt,
	})
}

func (s *Server) handleDaemonInvocationComplete(w http.ResponseWriter, r *http.Request) {
	runtime, ok := daemonRuntimeFrom(w, r)
	if !ok {
		s.writeServiceError(w, r, invalidDaemonIdentity())
		return
	}
	var req daemonInvocationCompleteRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	if err := s.execution.CompleteInvocation(
		r.Context(), runtime, r.PathValue("invocationID"), req.LeaseID,
		service.InvocationResult{
			Delivered: req.Result.Delivered, Summary: req.Result.Summary,
			NextBrief: req.Result.NextBrief, OpenQuestions: req.Result.OpenQuestions,
			Citations: req.Result.Citations, Clarify: req.Result.Clarify,
			InputTokens: req.Result.InputTokens, OutputTokens: req.Result.OutputTokens,
			CacheReadTokens: req.Result.CacheReadTokens, CostUSD: req.Result.CostUSD,
			ToolCalls: req.Result.ToolCalls,
		},
	); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, daemonStatusResponse{Status: "done"})
}

func (s *Server) handleDaemonInvocationFail(w http.ResponseWriter, r *http.Request) {
	runtime, ok := daemonRuntimeFrom(w, r)
	if !ok {
		s.writeServiceError(w, r, invalidDaemonIdentity())
		return
	}
	var req daemonInvocationFailRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	if err := s.execution.FailInvocation(
		r.Context(), runtime, r.PathValue("invocationID"), req.LeaseID,
		req.ErrorCode, req.ErrorMessage, req.Outcome,
		req.FailureClass, req.FailureSubtype,
	); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, daemonStatusResponse{Status: "failed"})
}

func invalidDaemonIdentity() *apperr.Error {
	return apperr.New(401, "invalid_runtime_token", "运行时令牌无效或已撤销。")
}

// daemonMCPConfigs resolves the bound MCP servers for an agent on the claim
// path; failures degrade to no config instead of blocking the run. In clarify
// mode only servers with an explicit precheck allowlist are handed out, with
// allowed_tools attached so the daemon can enforce it.
func (s *Server) daemonMCPConfigs(r *http.Request, workspaceID, agentID string, clarify bool) []daemonMCPConfig {
	if s.mcp == nil {
		return nil
	}
	configs, err := s.mcp.AgentConfigs(r.Context(), workspaceID, agentID)
	if err != nil {
		s.logger.WarnContext(r.Context(), "resolve agent mcp configs failed",
			"workspace_id", workspaceID, "agent_id", agentID, "error", err)
		return nil
	}
	items := make([]daemonMCPConfig, 0, len(configs))
	for _, config := range configs {
		if clarify && len(config.ClarifyTools) == 0 {
			continue
		}
		item := daemonMCPConfig{
			ServerID: config.ServerID, Name: config.Name,
			Transport: config.Transport, Command: config.Command,
			URL: config.URL, Env: config.Env, Headers: config.Headers,
		}
		if clarify {
			item.AllowedTools = config.ClarifyTools
		}
		items = append(items, item)
	}
	return items
}

type daemonMCPProbeResultRequest struct {
	LeaseID string            `json:"lease_id"`
	Tools   []json.RawMessage `json:"tools"`
	Error   string            `json:"error"`
}

// parseProbeTools accepts both the current [{name, description}] form and the
// legacy string array form reported by older daemons.
func parseProbeTools(raw []json.RawMessage) []domain.MCPTool {
	tools := make([]domain.MCPTool, 0, len(raw))
	for _, element := range raw {
		var name string
		if err := json.Unmarshal(element, &name); err == nil {
			if name != "" {
				tools = append(tools, domain.MCPTool{Name: name})
			}
			continue
		}
		var tool domain.MCPTool
		if err := json.Unmarshal(element, &tool); err == nil && tool.Name != "" {
			tools = append(tools, tool)
		}
	}
	return tools
}

func (s *Server) handleDaemonMCPProbeResult(w http.ResponseWriter, r *http.Request) {
	runtime, ok := daemonRuntimeFrom(w, r)
	if !ok {
		s.writeServiceError(w, r, invalidDaemonIdentity())
		return
	}
	var req daemonMCPProbeResultRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	if len(req.Error) > 2000 {
		req.Error = req.Error[:2000]
	}
	recorded, err := s.store.CompleteMCPProbe(
		r.Context(), s.store.Pool, runtime,
		r.PathValue("jobID"), req.LeaseID, parseProbeTools(req.Tools), req.Error,
	)
	if err != nil {
		s.writeServiceError(w, r, apperr.Cause(err))
		return
	}
	if !recorded {
		s.writeServiceError(w, r, apperr.Conflict("stale_lease", "探测租约已失效，结果被忽略。"))
		return
	}
	writeData(w, http.StatusOK, daemonStatusResponse{Status: "recorded"})
}
