package client

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"
	"time"

	"hotpotato/daemon/internal/adapter"
	"hotpotato/daemon/internal/mcpprobe"
)

type APIError struct {
	Status  int
	Code    string
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

type Client struct {
	baseURL         string
	token           string
	http            *http.Client
	SandboxKind     string
	SandboxRef      string
	Capabilities    map[string]bool
	Adapters        []string
	AdapterVersions map[string]string
	// RepositorySnapshot 返回「仓库 ID → 本地路径」的当前绑定，
	// 每次心跳随之上报；为 nil 时不上报（服务端保留旧映射）。
	RepositorySnapshot func() map[string]string
}

func New(baseURL, token string) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		token:   token,
		http:    &http.Client{Timeout: 40 * time.Second},
	}
}

// SetInsecureSkipVerify 跳过 TLS 证书校验，仅用于自签名证书的开发/内网部署。
func (c *Client) SetInsecureSkipVerify(skip bool) {
	if !skip {
		return
	}
	transport, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return
	}
	c.http.Transport = transport.Clone()
	c.http.Transport.(*http.Transport).TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // 用户显式开启
}

type envelope struct {
	Data  json.RawMessage `json:"data"`
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func (c *Client) do(ctx context.Context, method, path string, body any, out any) error {
	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNoContent {
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if err != nil {
		return err
	}
	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return fmt.Errorf("服务端返回了非 JSON 响应 (%d): %s", res.StatusCode, truncate(string(raw), 200))
	}
	if env.Error != nil {
		return &APIError{Status: res.StatusCode, Code: env.Error.Code, Message: env.Error.Message}
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("服务端状态码 %d", res.StatusCode)
	}
	if out != nil {
		if len(env.Data) == 0 || string(env.Data) == "null" {
			return errors.New("服务端返回空数据")
		}
		if err := json.Unmarshal(env.Data, out); err != nil {
			return err
		}
	}
	return nil
}

type HeartbeatResponse struct {
	RuntimeID   string    `json:"runtime_id"`
	Name        string    `json:"name"`
	Reactivated int       `json:"reactivated"`
	ServerTime  time.Time `json:"server_time"`
}

func (c *Client) Heartbeat(ctx context.Context, version string) (HeartbeatResponse, error) {
	var out HeartbeatResponse
	body := map[string]any{"version": version}
	if len(c.Capabilities) > 0 {
		body["capabilities"] = c.Capabilities
	}
	if len(c.Adapters) > 0 {
		body["adapters"] = c.Adapters
	}
	if len(c.AdapterVersions) > 0 {
		body["adapter_versions"] = c.AdapterVersions
	}
	if c.SandboxKind != "" {
		body["sandbox_kind"] = c.SandboxKind
		body["sandbox_ref"] = c.SandboxRef
	}
	if c.RepositorySnapshot != nil {
		body["repositories"] = c.RepositorySnapshot()
	}
	err := c.do(ctx, http.MethodPost, "/api/daemon/heartbeat", body, &out)
	return out, err
}

// RepositoryRef 是服务端登记的逻辑仓库，用于本地绑定页的待绑定列表。
type RepositoryRef struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Kind          string `json:"kind"`
	Mode          string `json:"execution_mode"`
	DefaultBranch string `json:"default_branch"`
	CreatedAt     string `json:"created_at"`
}

// SetRepositoryKind 在绑定流程里同步位置类型（git ↔ workdir）。
func (c *Client) SetRepositoryKind(ctx context.Context, repositoryID, kind string) error {
	return c.do(ctx, http.MethodPost,
		"/api/daemon/repositories/"+repositoryID+"/kind",
		map[string]string{"kind": kind}, nil)
}

func (c *Client) ListRepositories(ctx context.Context) ([]RepositoryRef, error) {
	var out struct {
		Repositories []RepositoryRef `json:"repositories"`
	}
	err := c.do(ctx, http.MethodGet, "/api/daemon/repositories", nil, &out)
	return out.Repositories, err
}

type PreviousHandoff struct {
	Summary       string                    `json:"summary"`
	NextBrief     string                    `json:"next_brief"`
	OpenQuestions []string                  `json:"open_questions"`
	Contract      *adapter.PreviousContract `json:"contract"`
	RunID         string                    `json:"run_id"`
}

type ClaimRepository struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	Mode       string `json:"mode"`
	BaseBranch string `json:"base_branch"`
	Branch     string `json:"branch"`
	Baseline   string `json:"baseline"`
}

type TriggerComment struct {
	Author    string    `json:"author"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}

type ClaimResume struct {
	FromRunID string         `json:"from_run_id"`
	Mode      string         `json:"mode"`
	Context   map[string]any `json:"context"`
}

type ClaimMCPServer struct {
	ServerID     string            `json:"server_id"`
	Name         string            `json:"name"`
	Transport    string            `json:"transport"`
	Command      string            `json:"command"`
	URL          string            `json:"url"`
	Env          map[string]string `json:"env"`
	Headers      map[string]string `json:"headers"`
	AllowedTools []string          `json:"allowed_tools"`
}

type ClaimMCPProbe struct {
	JobID     string            `json:"job_id"`
	ServerID  string            `json:"server_id"`
	Transport string            `json:"transport"`
	Command   string            `json:"command"`
	URL       string            `json:"url"`
	Env       map[string]string `json:"env"`
	Headers   map[string]string `json:"headers"`
}

type Claim struct {
	Mode           string           `json:"mode"`
	RunID          string           `json:"run_id"`
	InvocationID   *string          `json:"invocation_id"`
	Prompt         string           `json:"prompt"`
	TriggerComment *TriggerComment  `json:"trigger_comment"`
	Intent         string           `json:"intent"`
	Clarification  json.RawMessage  `json:"clarification"`
	WorkspaceID    string           `json:"workspace_id"`
	Repository     *ClaimRepository `json:"repository"`
	Resume         *ClaimResume     `json:"resume"`
	MCPServers     []ClaimMCPServer `json:"mcp_servers"`
	MCPProbe       *ClaimMCPProbe   `json:"mcp_probe"`
	LeaseID        string           `json:"lease_id"`
	LeaseExpiresAt time.Time        `json:"lease_expires_at"`
	Attempt        int              `json:"attempt"`
	MaxAttempts    int              `json:"max_attempts"`
	HasNext        bool             `json:"has_next"`
	Issue          struct {
		ID          string `json:"id"`
		Title       string `json:"title"`
		Description string `json:"description"`
	} `json:"issue"`
	Turn struct {
		ID       string `json:"id"`
		Position int    `json:"position"`
		Title    string `json:"title"`
		Brief    string `json:"brief"`
	} `json:"turn"`
	Agent struct {
		ID           string `json:"id"`
		Name         string `json:"name"`
		Instructions string `json:"instructions"`
		AdapterID    string `json:"adapter_id"`
		// Model is an adapter-specific override (empty = CLI default).
		Model string `json:"model"`
		// TurnTimeoutMinutes overrides the daemon run timeout when > 0.
		TurnTimeoutMinutes int `json:"turn_timeout_minutes"`
	} `json:"agent"`
	Runtime struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"runtime"`
	KnowledgeNote   string           `json:"knowledge_note"`
	SkillsNote      string           `json:"skills_note"`
	PreviousHandoff *PreviousHandoff `json:"previous_handoff"`
}

func (c *Client) Claim(ctx context.Context, wait time.Duration) (*Claim, error) {
	var out Claim
	err := c.do(ctx, http.MethodGet, "/api/daemon/runs/claim?wait="+wait.String(), nil, &out)
	if err != nil {
		var apiErr *APIError
		if errors.As(err, &apiErr) {
			return nil, err
		}
		return nil, err
	}
	if out.Mode == "" {
		return nil, nil
	}
	return &out, nil
}

// ReportMCPProbeResult uploads the outcome of an MCP probe job; a 409 means
// the lease expired and the result was discarded.
func (c *Client) ReportMCPProbeResult(
	ctx context.Context, jobID, leaseID string, tools []mcpprobe.Tool, probeErr string,
) error {
	if tools == nil {
		tools = []mcpprobe.Tool{}
	}
	return c.do(ctx, http.MethodPost, "/api/daemon/mcp-probes/"+jobID+"/result",
		map[string]any{"lease_id": leaseID, "tools": tools, "error": probeErr}, nil)
}

func (c *Client) InvocationHeartbeat(
	ctx context.Context, invocationID, leaseID string,
) (RunHeartbeatResponse, error) {
	var out RunHeartbeatResponse
	err := c.do(ctx, http.MethodPost,
		"/api/daemon/invocations/"+invocationID+"/heartbeat",
		map[string]string{"lease_id": leaseID}, &out)
	return out, err
}

type InvocationResult struct {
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
}

func (c *Client) CompleteInvocation(
	ctx context.Context, invocationID, leaseID string, result InvocationResult,
) error {
	return c.do(ctx, http.MethodPost,
		"/api/daemon/invocations/"+invocationID+"/complete",
		map[string]any{"lease_id": leaseID, "result": result}, nil)
}

// FailureInfo 是失败分类与留档：class 回答「是谁的问题」（infra/parse/exit/
// timeout），subtype 是展示用子类（如「网关错误 502」），excerpt 是截断后的
// 原始输出片段，进数据库供 UI 展开；完整原文由 daemon 另传 failure artifact。
type FailureInfo struct {
	Class   string `json:"failure_class"`
	Subtype string `json:"failure_subtype"`
	Excerpt string `json:"failure_excerpt,omitempty"`
}

func (c *Client) FailInvocation(
	ctx context.Context, invocationID, leaseID, code, message, outcome string,
	failure *FailureInfo,
) error {
	body := map[string]any{
		"lease_id": leaseID, "error_code": code, "error_message": message,
	}
	if outcome != "" {
		body["outcome"] = outcome
	}
	if failure != nil {
		body["failure_class"] = failure.Class
		body["failure_subtype"] = failure.Subtype
		if failure.Excerpt != "" {
			body["failure_excerpt"] = failure.Excerpt
		}
	}
	return c.do(ctx, http.MethodPost,
		"/api/daemon/invocations/"+invocationID+"/fail", body, nil)
}

type RunHeartbeatResponse struct {
	CancelRequested bool      `json:"cancel_requested"`
	LeaseExpiresAt  time.Time `json:"lease_expires_at"`
}

func (c *Client) RunHeartbeat(ctx context.Context, runID, leaseID string) (RunHeartbeatResponse, error) {
	return c.RunHeartbeatWithSandbox(ctx, runID, leaseID, c.SandboxKind, c.SandboxRef)
}

func (c *Client) RunHeartbeatWithSandbox(
	ctx context.Context, runID, leaseID, sandboxKind, sandboxRef string,
) (RunHeartbeatResponse, error) {
	var out RunHeartbeatResponse
	body := map[string]string{"lease_id": leaseID}
	if sandboxKind != "" {
		body["sandbox_kind"] = sandboxKind
		body["sandbox_ref"] = sandboxRef
	}
	err := c.do(ctx, http.MethodPost, "/api/daemon/runs/"+runID+"/heartbeat", body, &out)
	return out, err
}

type RunContextComment struct {
	Author    string    `json:"author"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}

type RunContext struct {
	Issue struct {
		ID          string `json:"id"`
		Title       string `json:"title"`
		Description string `json:"description"`
	} `json:"issue"`
	Turn struct {
		ID       string `json:"id"`
		Position int    `json:"position"`
		Title    string `json:"title"`
		Brief    string `json:"brief"`
	} `json:"turn"`
	PreviousSummary string              `json:"previous_summary"`
	Comments        []RunContextComment `json:"comments"`
}

func (c *Client) RunContext(ctx context.Context, runID, leaseID string) (RunContext, error) {
	var out RunContext
	path := "/api/daemon/runs/" + url.PathEscape(runID) + "/context?lease_id=" +
		url.QueryEscape(leaseID)
	err := c.do(ctx, http.MethodGet, path, nil, &out)
	return out, err
}

type Event struct {
	Seq     int            `json:"seq"`
	Kind    string         `json:"kind"`
	Content string         `json:"content"`
	Payload map[string]any `json:"payload,omitempty"`
}

func (c *Client) Events(ctx context.Context, runID, leaseID string, events []Event) (int, error) {
	var out struct {
		Accepted int `json:"accepted"`
	}
	err := c.do(ctx, http.MethodPost, "/api/daemon/runs/"+runID+"/events",
		map[string]any{"lease_id": leaseID, "events": events}, &out)
	return out.Accepted, err
}

func (c *Client) InvocationEvents(
	ctx context.Context, invocationID, leaseID string, events []Event,
) (int, error) {
	var out struct {
		Accepted int `json:"accepted"`
	}
	err := c.do(ctx, http.MethodPost, "/api/daemon/invocations/"+invocationID+"/events",
		map[string]any{"lease_id": leaseID, "events": events}, &out)
	return out.Accepted, err
}

type ArtifactResult struct {
	Path        string `json:"path"`
	Kind        string `json:"kind,omitempty"`
	Description string `json:"description,omitempty"`
	SHA256      string `json:"sha256,omitempty"`
	Size        int64  `json:"size,omitempty"`
	Verified    bool   `json:"verified"`
	// HashStatus：hashed（已算 sha256）| skipped（>256MB 跳哈希）。
	HashStatus string `json:"hash_status,omitempty"`
	// Reclassified：模型申报成交付物、daemon 按规则自动归入过程文件。
	Reclassified bool `json:"reclassified,omitempty"`
}

type CheckResult struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	Evidence   string `json:"evidence,omitempty"`
	ReRunnable bool   `json:"rerunnable,omitempty"`
}

type Result struct {
	Delivered          string           `json:"delivered"`
	Summary            string           `json:"summary"`
	NextBrief          string           `json:"next_brief"`
	OpenQuestions      []string         `json:"open_questions"`
	Citations          []string         `json:"citations"`
	Status             string           `json:"status,omitempty"`
	BlockedBy          string           `json:"blocked_by,omitempty"`
	Confidence         string           `json:"confidence,omitempty"`
	Artifacts          []ArtifactResult `json:"artifacts,omitempty"`
	ProcessFiles       []ArtifactResult `json:"process_files,omitempty"`
	Checks             []CheckResult    `json:"checks,omitempty"`
	InputTokens        int64            `json:"input_tokens"`
	OutputTokens       int64            `json:"output_tokens"`
	CacheReadTokens    int64            `json:"cache_read_tokens"`
	CostUSD            float64          `json:"cost_usd"`
	ToolCalls          int              `json:"tool_calls"`
	RepositoryBranch   string           `json:"repository_branch"`
	RepositoryBaseline string           `json:"repository_baseline"`
	RepositoryHead     string           `json:"repository_head"`
}

type RepositoryMetadata struct {
	Branch   string `json:"repository_branch"`
	Baseline string `json:"repository_baseline"`
	Head     string `json:"repository_head"`
}

func (c *Client) Complete(ctx context.Context, runID, leaseID string, result Result) error {
	return c.do(ctx, http.MethodPost, "/api/daemon/runs/"+runID+"/complete",
		map[string]any{"lease_id": leaseID, "result": result}, nil)
}

func (c *Client) Fail(ctx context.Context, runID, leaseID, code, message, outcome string) error {
	return c.FailWithRepository(ctx, runID, leaseID, code, message, outcome, nil, nil)
}

func (c *Client) FailWithRepository(
	ctx context.Context, runID, leaseID, code, message, outcome string,
	repository *RepositoryMetadata, failure *FailureInfo,
) error {
	body := map[string]any{
		"lease_id": leaseID, "error_code": code, "error_message": message,
	}
	if outcome != "" {
		body["outcome"] = outcome
	}
	if repository != nil {
		body["repository_branch"] = repository.Branch
		body["repository_baseline"] = repository.Baseline
		body["repository_head"] = repository.Head
	}
	if failure != nil {
		body["failure_class"] = failure.Class
		body["failure_subtype"] = failure.Subtype
		if failure.Excerpt != "" {
			body["failure_excerpt"] = failure.Excerpt
		}
	}
	return c.do(ctx, http.MethodPost, "/api/daemon/runs/"+runID+"/fail", body, nil)
}

func (c *Client) UploadArtifact(
	ctx context.Context, runID, leaseID, kind, name, mimeType string, data []byte,
) error {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("lease_id", leaseID); err != nil {
		return err
	}
	if err := writer.WriteField("kind", kind); err != nil {
		return err
	}
	if err := writer.WriteField("name", name); err != nil {
		return err
	}
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename="%s"`, name))
	header.Set("Content-Type", mimeType)
	part, err := writer.CreatePart(header)
	if err != nil {
		return err
	}
	if _, err := part.Write(data); err != nil {
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(
		ctx, http.MethodPost, c.baseURL+"/api/daemon/runs/"+runID+"/artifacts", &body,
	)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", writer.FormDataContentType())
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if err != nil {
		return err
	}
	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return fmt.Errorf("服务端返回了非 JSON 响应 (%d)", res.StatusCode)
	}
	if env.Error != nil {
		return &APIError{Status: res.StatusCode, Code: env.Error.Code, Message: env.Error.Message}
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("服务端状态码 %d", res.StatusCode)
	}
	return nil
}

func truncate(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + "…"
}
