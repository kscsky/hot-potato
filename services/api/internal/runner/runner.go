package runner

import "context"

type Request struct {
	RunID         string
	WorkspaceID   string
	IssueID       string
	TurnID        string
	AgentID       string
	AgentName     string
	TurnTitle     string
	TurnBrief     string
	KnowledgeNote string
	SkillsNote    string
	Attempt       int
	HasNext       bool
}

type Result struct {
	Delivered     string
	Summary       string
	NextBrief     string
	OpenQuestions []string
}

// Runner is the replaceable execution boundary. The API and UI depend only on
// run state and handoffs; a real daemon can implement this interface later.
type Runner interface {
	Run(ctx context.Context, req Request) (Result, error)
}

type Failure struct {
	Code    string
	Message string
}

func (f *Failure) Error() string {
	return f.Code + ": " + f.Message
}

func AsFailure(err error) *Failure {
	if failure, ok := err.(*Failure); ok {
		return failure
	}
	return &Failure{Code: "runner_error", Message: "执行器未能完成这一棒。"}
}
