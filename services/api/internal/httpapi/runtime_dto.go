package httpapi

import (
	"time"

	"hotpotato/api/internal/domain"
)

type runtimeDTO struct {
	ID               string            `json:"id"`
	Name             string            `json:"name"`
	Status           string            `json:"status"`
	Online           bool              `json:"online"`
	Version          string            `json:"version"`
	TokenPrefix      string            `json:"token_prefix"`
	LastSeenAt       *time.Time        `json:"last_seen_at"`
	LastRotatedAt    *time.Time        `json:"last_rotated_at"`
	CreatedAt        time.Time         `json:"created_at"`
	AgentCount       int               `json:"agent_count"`
	Capabilities     map[string]bool   `json:"capabilities"`
	Adapters         []string          `json:"adapters"`
	AdapterVersions  map[string]string `json:"adapter_versions"`
	DisabledAdapters []string          `json:"disabled_adapters"`
	SandboxKind      string            `json:"sandbox_kind"`
	SandboxRef       string            `json:"sandbox_ref"`
	IsDefault        bool              `json:"is_default"`
}

type runtimesResponse struct {
	Runtimes []runtimeDTO `json:"runtimes"`
}

type createRuntimeRequest struct {
	Name string `json:"name"`
}

type createRuntimeResponse struct {
	Runtime runtimeDTO `json:"runtime"`
	Token   string     `json:"token"`
}

type runtimeResponse struct {
	Runtime runtimeDTO `json:"runtime"`
}

type runDTO struct {
	ID                 string         `json:"id"`
	IssueID            string         `json:"issue_id"`
	TurnID             string         `json:"turn_id"`
	AgentID            string         `json:"agent_id"`
	RuntimeID          *string        `json:"runtime_id"`
	RuntimeName        string         `json:"runtime_name"`
	Status             string         `json:"status"`
	Attempt            int            `json:"attempt"`
	MaxAttempts        int            `json:"max_attempts"`
	ErrorCode          *string        `json:"error_code"`
	ErrorMessage       *string        `json:"error_message"`
	FailureClass       string         `json:"failure_class"`
	FailureSubtype     string         `json:"failure_subtype"`
	FailureExcerpt     string         `json:"failure_excerpt"`
	StartedAt          *time.Time     `json:"started_at"`
	FinishedAt         *time.Time     `json:"finished_at"`
	CancelRequestedAt  *time.Time     `json:"cancel_requested_at"`
	SandboxKind        string         `json:"sandbox_kind"`
	SandboxRef         string         `json:"sandbox_ref"`
	InputTokens        int64          `json:"input_tokens"`
	OutputTokens       int64          `json:"output_tokens"`
	CacheReadTokens    int64          `json:"cache_read_tokens"`
	CostUSD            float64        `json:"cost_usd"`
	ToolCalls          int            `json:"tool_calls"`
	RepositoryID       *string        `json:"repository_id"`
	RepositoryBranch   string         `json:"repository_branch"`
	RepositoryBaseline string         `json:"repository_baseline"`
	RepositoryHead     string         `json:"repository_head"`
	ResumeFromRunID    *string        `json:"resume_from_run_id"`
	ResumeMode         string         `json:"resume_mode"`
	RetryContext       map[string]any `json:"retry_context"`
	CreatedAt          time.Time      `json:"created_at"`
}

type runsResponse struct {
	Runs []runDTO `json:"runs"`
}

type runEventDTO struct {
	ID        int64          `json:"id"`
	Seq       int            `json:"seq"`
	Kind      string         `json:"kind"`
	Content   string         `json:"content"`
	Payload   map[string]any `json:"payload"`
	CreatedAt time.Time      `json:"created_at"`
}

type runEventsResponse struct {
	Events    []runEventDTO `json:"events"`
	NextAfter int64         `json:"next_after"`
}

func toRuntimeDTO(runtime domain.Runtime) runtimeDTO {
	online := runtime.IsOnline(time.Now())
	status := runtime.Status
	if runtime.RevokedAt != nil {
		status = "offline"
	}
	capabilities := runtime.Capabilities
	if capabilities == nil {
		capabilities = map[string]bool{}
	}
	adapters := runtime.Adapters
	if adapters == nil {
		adapters = []string{}
	}
	adapterVersions := runtime.AdapterVersions
	if adapterVersions == nil {
		adapterVersions = map[string]string{}
	}
	disabledAdapters := runtime.DisabledAdapters
	if disabledAdapters == nil {
		disabledAdapters = []string{}
	}
	return runtimeDTO{
		ID: runtime.ID, Name: runtime.Name, Status: status, Online: online,
		Version: runtime.Version, TokenPrefix: runtime.TokenPrefix,
		LastSeenAt: runtime.LastSeenAt, LastRotatedAt: runtime.LastRotatedAt,
		CreatedAt: runtime.CreatedAt, AgentCount: runtime.AgentCount,
		Capabilities: capabilities, Adapters: adapters,
		AdapterVersions: adapterVersions, DisabledAdapters: disabledAdapters,
		SandboxKind: runtime.SandboxKind, SandboxRef: runtime.SandboxRef,
		IsDefault: runtime.IsDefault,
	}
}

func toRunDTO(run domain.Run) runDTO {
	return runDTO{
		ID: run.ID, IssueID: run.IssueID, TurnID: run.TurnID, AgentID: run.AgentID,
		RuntimeID: run.RuntimeID, RuntimeName: run.RuntimeName,
		Status: run.Status, Attempt: run.Attempt, MaxAttempts: run.MaxAttempts,
		ErrorCode: run.ErrorCode, ErrorMessage: run.ErrorMessage,
		FailureClass: run.FailureClass, FailureSubtype: run.FailureSubtype,
		FailureExcerpt: run.FailureExcerpt,
		StartedAt:      run.StartedAt, FinishedAt: run.FinishedAt,
		CancelRequestedAt: run.CancelRequestedAt, SandboxKind: run.SandboxKind,
		SandboxRef: run.SandboxRef, InputTokens: run.InputTokens,
		OutputTokens: run.OutputTokens, CacheReadTokens: run.CacheReadTokens,
		CostUSD: run.CostUSD, ToolCalls: run.ToolCalls, RepositoryID: run.RepositoryID,
		RepositoryBranch: run.RepositoryBranch, RepositoryBaseline: run.RepositoryBaseline,
		RepositoryHead:  run.RepositoryHead,
		ResumeFromRunID: run.ResumeFromRunID, ResumeMode: run.ResumeMode,
		RetryContext: retryContextOrEmpty(run.RetryContext), CreatedAt: run.CreatedAt,
	}
}

func retryContextOrEmpty(context map[string]any) map[string]any {
	if context == nil {
		return map[string]any{}
	}
	return context
}

func toRunEventDTO(event domain.RunEvent) runEventDTO {
	payload := event.Payload
	if payload == nil {
		payload = map[string]any{}
	}
	return runEventDTO{
		ID: event.ID, Seq: event.Seq, Kind: event.Kind,
		Content: event.Content, Payload: payload, CreatedAt: event.CreatedAt,
	}
}
