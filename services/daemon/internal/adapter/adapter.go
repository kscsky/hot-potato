package adapter

import (
	"context"
	"encoding/json"
	"time"
)

type CommentTrigger struct {
	Author    string
	Body      string
	CreatedAt time.Time
}

// MCPServer is one MCP server resolved for the agent running this invocation,
// with secrets already decrypted by the API. AllowedTools is only set during
// clarify/precheck invocations: stdio servers are then spawned through the
// filtering mcp-proxy so only those tools are reachable.
type MCPServer struct {
	Name         string
	Transport    string
	Command      string
	URL          string
	Env          map[string]string
	Headers      map[string]string
	AllowedTools []string
}

// PreviousContract 是上一棒交付契约（handoff/2）在接力上下文中的投影：
// API 在领取响应里原样下发，daemon 注入下一棒提示词。Verified 是 daemon 在
// 上一棒运行目录实测的结果——false 表示模型声称了但文件不存在。
type PreviousContractArtifact struct {
	Path        string `json:"path"`
	Kind        string `json:"kind,omitempty"`
	Description string `json:"description,omitempty"`
	SHA256      string `json:"sha256,omitempty"`
	Size        int64  `json:"size,omitempty"`
	Verified    bool   `json:"verified"`
}

type PreviousContractCheck struct {
	Name     string `json:"name"`
	Status   string `json:"status"`
	Evidence string `json:"evidence,omitempty"`
}

type PreviousContract struct {
	Status     string                     `json:"status"`
	BlockedBy  string                     `json:"blocked_by,omitempty"`
	Confidence string                     `json:"confidence,omitempty"`
	Delivered  string                     `json:"delivered,omitempty"`
	Artifacts  []PreviousContractArtifact `json:"artifacts,omitempty"`
	Checks     []PreviousContractCheck    `json:"checks,omitempty"`
}

// HasArtifacts 报告契约里是否有交付物清单。
func (c *PreviousContract) HasArtifacts() bool {
	return c != nil && len(c.Artifacts) > 0
}

type Invocation struct {
	Mode              string
	RunID             string
	WorkspaceID       string
	LeaseID           string
	IssueTitle        string
	IssueDescription  string
	TurnTitle         string
	TurnBrief         string
	TurnPosition      int
	AgentName         string
	AgentInstructions string
	// AgentModel is an adapter-specific model override (empty = CLI default).
	AgentModel        string
	PreviousSummary   string
	PreviousNextBrief string
	PreviousQuestions []string
	// PreviousContract 是上一棒的交付契约（可能为 nil：v1 交接或首棒）。
	PreviousContract *PreviousContract
	// PreviousRunDir 是产出上一棒交接的运行目录（可能为空或不可达：
	// 上一棒可能在另一台机器/另一个 work-root 上跑）。仅供只读引用。
	PreviousRunDir       string
	KnowledgeNote        string
	SkillsNote           string
	ClarifyContext       string
	ClarificationContext string
	TriggerComment       *CommentTrigger
	MCPServers           []MCPServer
	ResumeMode           string
	ResumeFromRunID      string
	RetryContext         map[string]any
	WorkDir              string
	HasNext              bool
}

type Usage struct {
	InputTokens     int64
	OutputTokens    int64
	CacheReadTokens int64
	CostUSD         float64
	ToolCalls       int
}

func (u *Usage) Add(other Usage) {
	u.InputTokens += other.InputTokens
	u.OutputTokens += other.OutputTokens
	u.CacheReadTokens += other.CacheReadTokens
	u.CostUSD += other.CostUSD
	u.ToolCalls += other.ToolCalls
}

func (u Usage) TotalTokens() int64 {
	return u.InputTokens + u.OutputTokens + u.CacheReadTokens
}

type Result struct {
	Delivered          string          `json:"delivered"`
	Summary            string          `json:"summary"`
	NextBrief          string          `json:"next_brief"`
	OpenQuestions      []string        `json:"open_questions"`
	Citations          []string        `json:"citations"`
	Status             string          `json:"status,omitempty"`
	BlockedBy          string          `json:"blocked_by,omitempty"`
	Confidence         string          `json:"confidence,omitempty"`
	Artifacts          []ArtifactDraft `json:"artifacts,omitempty"`
	ProcessFiles       []ArtifactDraft `json:"process_files,omitempty"`
	Checks             []CheckDraft    `json:"checks,omitempty"`
	RepositoryBranch   string          `json:"-"`
	RepositoryBaseline string          `json:"-"`
	RepositoryHead     string          `json:"-"`
	Usage              Usage           `json:"-"`
	Clarify            json.RawMessage `json:"-"`
}

// ArtifactDraft 是模型登记的交付物；sha256/size/verified 由 daemon 在运行目录实测，
// 模型自报的这三个字段一律忽略。
type ArtifactDraft struct {
	Path        string `json:"path"`
	Kind        string `json:"kind,omitempty"`
	Description string `json:"description,omitempty"`
	SHA256      string `json:"sha256,omitempty"`
	Size        int64  `json:"size,omitempty"`
	Verified    bool   `json:"verified"`
	// HashStatus：hashed（已算 sha256）| skipped（>256MB 跳哈希，≠完整性已验证）。
	HashStatus string `json:"hash_status,omitempty"`
	// Reclassified：模型把它申报成交付物，daemon 按规则自动归入过程文件。
	Reclassified bool `json:"reclassified,omitempty"`
}

// CheckDraft 是模型自报的验证结果；authority 标记谁对结果负责——self（模型自报，
// 平台不背书）| daemon（平台实测，可重跑）| reviewer（人工复核）。
type CheckDraft struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	Evidence   string `json:"evidence,omitempty"`
	Authority  string `json:"authority,omitempty"`
	ReRunnable bool   `json:"rerunnable,omitempty"`
}

type Event struct {
	Kind    string
	Content string
	Payload map[string]any
}

type Adapter interface {
	Name() string
	Run(ctx context.Context, invocation Invocation, emit func(Event) error) (Result, error)
}
