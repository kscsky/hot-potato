package adapter

import (
	"context"
	"time"
)

type CommentTrigger struct {
	Author    string
	Body      string
	CreatedAt time.Time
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
	PreviousSummary   string
	PreviousNextBrief string
	PreviousQuestions []string
	KnowledgeNote     string
	SkillsNote        string
	TriggerComment    *CommentTrigger
	WorkDir           string
	HasNext           bool
}

type Result struct {
	Delivered          string   `json:"delivered"`
	Summary            string   `json:"summary"`
	NextBrief          string   `json:"next_brief"`
	OpenQuestions      []string `json:"open_questions"`
	Citations          []string `json:"citations"`
	RepositoryBranch   string   `json:"-"`
	RepositoryBaseline string   `json:"-"`
	RepositoryHead     string   `json:"-"`
}

type Event struct {
	Kind    string
	Content string
}

type Adapter interface {
	Name() string
	Run(ctx context.Context, invocation Invocation, emit func(Event) error) (Result, error)
}
