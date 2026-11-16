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
// with secrets already decrypted by the API.
type MCPServer struct {
	Name      string
	Transport string
	Command   string
	URL       string
	Env       map[string]string
	Headers   map[string]string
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
	AgentModel           string
	PreviousSummary      string
	PreviousNextBrief    string
	PreviousQuestions    []string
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
}

// CheckDraft 是模型自报的验证结果；rerunnable 由 daemon 标记，表示可在运行目录重跑取证。
type CheckDraft struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	Evidence   string `json:"evidence,omitempty"`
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
