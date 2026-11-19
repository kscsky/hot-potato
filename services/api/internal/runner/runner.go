package runner

import (
	"context"

	"hotpotato/api/internal/service"
)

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
	// Contract 是 handoff v2 契约（交付物/检查/机器状态）。mock runner 填充一套
	// 完整 fixture，让 dev 与 e2e 也能渲染交付物清单、检查来源等全部面板；
	// 其他 runner 留空时按 v1 交接处理。
	Contract service.HandoffContract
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
