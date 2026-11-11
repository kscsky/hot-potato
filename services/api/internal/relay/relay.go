// Package relay contains the pure Hot Potato turn state machine.
// It has no database or transport dependencies so the rules can be tested
// exhaustively and reused by the service layer.
package relay

import "unicode/utf8"

type HolderKind string

const (
	HolderMember HolderKind = "member"
	HolderAgent  HolderKind = "agent"
)

func ValidHolderKind(kind HolderKind) bool {
	return kind == HolderMember || kind == HolderAgent
}

type TurnState string

const (
	StatePending TurnState = "pending"
	StateReady   TurnState = "ready"
	StateRunning TurnState = "running"
	StateReview  TurnState = "review"
	StateWaiting TurnState = "waiting"
	StateDone    TurnState = "done"
	StateSkipped TurnState = "skipped"
)

func (s TurnState) IsActive() bool {
	switch s {
	case StateReady, StateRunning, StateReview, StateWaiting:
		return true
	default:
		return false
	}
}

type WaitingReason string

const (
	ReasonNoAgent               WaitingReason = "no_agent"
	ReasonAgentDisabled         WaitingReason = "agent_disabled"
	ReasonAgentDeleted          WaitingReason = "agent_deleted"
	ReasonAgentFailed           WaitingReason = "agent_failed"
	ReasonNoHolder              WaitingReason = "no_holder"
	ReasonRuntimeOffline        WaitingReason = "runtime_offline"
	ReasonNoRuntime             WaitingReason = "no_runtime"
	ReasonRepositoryMissing     WaitingReason = "repository_missing"
	ReasonRepositoryBusy        WaitingReason = "repository_busy"
	ReasonRepositoryUnsupported WaitingReason = "repository_unsupported"
	ReasonAdapterUnavailable    WaitingReason = "adapter_unavailable"
	ReasonNeedsStart            WaitingReason = "needs_start"
)

type Holder struct {
	Kind             HolderKind
	ID               string
	Exists           bool
	Deleted          bool
	Enabled          bool
	RuntimeBound     bool
	RuntimeOnline    bool
	RuntimeRevoked   bool
	AdapterID        string
	AdapterAvailable bool
}

type Options struct {
	MockEnabled bool
	ManualStart bool
}

func (h Holder) Assigned() bool {
	return h.ID != ""
}

type Activation struct {
	State    TurnState
	Reason   WaitingReason
	NeedsRun bool
}

// Activate decides the only legal state for a turn that becomes current.
func Activate(holder Holder, opts Options) Activation {
	if !holder.Assigned() {
		return Activation{State: StateWaiting, Reason: ReasonNoAgent}
	}
	if holder.Kind == HolderMember {
		if !holder.Exists {
			return Activation{State: StateWaiting, Reason: ReasonNoHolder}
		}
		return Activation{State: StateReady}
	}
	switch {
	case !holder.Exists:
		return Activation{State: StateWaiting, Reason: ReasonNoHolder}
	case holder.Deleted:
		return Activation{State: StateWaiting, Reason: ReasonAgentDeleted}
	case !holder.Enabled:
		return Activation{State: StateWaiting, Reason: ReasonAgentDisabled}
	case holder.RuntimeBound && (holder.RuntimeRevoked || !holder.RuntimeOnline):
		return Activation{State: StateWaiting, Reason: ReasonRuntimeOffline}
	case holder.RuntimeBound && holder.AdapterID != "" && !holder.AdapterAvailable:
		return Activation{State: StateWaiting, Reason: ReasonAdapterUnavailable}
	case !holder.RuntimeBound && !opts.MockEnabled:
		return Activation{State: StateWaiting, Reason: ReasonNoRuntime}
	case opts.ManualStart:
		return Activation{State: StateWaiting, Reason: ReasonNeedsStart}
	default:
		return Activation{State: StateRunning, NeedsRun: true}
	}
}

type Actor struct {
	UserID         string
	CanManage      bool
	IsIssueCreator bool
}

type GuardError struct {
	Code    string
	Message string
}

func (e *GuardError) Error() string {
	return e.Code + ": " + e.Message
}

func stateChanged() *GuardError {
	return &GuardError{
		Code:    "turn_state_changed",
		Message: "这一棒已经不在预期状态，请刷新后重试。",
	}
}

func forbidden(code, message string) *GuardError {
	return &GuardError{Code: code, Message: message}
}

// GuardPass: the turn must be ready, and the actor must be its human holder
// or a workspace manager.
func GuardPass(state TurnState, actor Actor, isHumanHolder bool) error {
	if state != StateReady {
		return stateChanged()
	}
	if !isHumanHolder && !actor.CanManage {
		return forbidden("not_turn_holder", "只有当前承接人或工作区管理者可以交棒。")
	}
	return nil
}

// GuardApprove: only a reviewed turn with a delivered handoff can be accepted.
func GuardApprove(state TurnState, actor Actor) error {
	if state != StateReview {
		return stateChanged()
	}
	if !actor.CanManage && !actor.IsIssueCreator {
		return forbidden("not_reviewer", "只有工作区管理者或任务创建者可以审核这一棒。")
	}
	return nil
}

// GuardAssign: waiting, ready, or reviewed turns can be reassigned by a
// manager. Reassigning a reviewed turn is the phase-one "send back" path.
func GuardAssign(state TurnState, actor Actor) error {
	switch state {
	case StateWaiting, StateReady, StateReview:
	default:
		return stateChanged()
	}
	if !actor.CanManage {
		return forbidden("forbidden", "只有工作区所有者和管理员可以指派这一棒。")
	}
	return nil
}

// GuardSkip: stuck or reviewable turns can be skipped by a manager.
func GuardSkip(state TurnState, actor Actor) error {
	switch state {
	case StateReady, StateWaiting, StateReview:
	default:
		return stateChanged()
	}
	if !actor.CanManage {
		return forbidden("forbidden", "只有工作区所有者和管理员可以跳过这一棒。")
	}
	return nil
}

const (
	maxSummary    = 4000
	maxNextBrief  = 2000
	maxQuestion   = 500
	maxQuestions  = 50
	maxSkipReason = 500
)

// ValidateHandoff enforces the handoff contract. next_brief is only required
// when another turn follows.
func ValidateHandoff(summary, nextBrief string, hasNext bool, questions []string) map[string]string {
	fields := map[string]string{}

	if summary == "" {
		fields["summary"] = "请写下这一棒的摘要。"
	} else if utf8.RuneCountInString(summary) > maxSummary {
		fields["summary"] = "摘要最多 4000 个字符。"
	}

	if hasNext && nextBrief == "" {
		fields["next_brief"] = "请告诉下一棒承接人要做什么。"
	} else if utf8.RuneCountInString(nextBrief) > maxNextBrief {
		fields["next_brief"] = "下一棒说明最多 2000 个字符。"
	}

	if len(questions) > maxQuestions {
		fields["open_questions"] = "未决问题最多 50 条。"
	}
	for _, question := range questions {
		if utf8.RuneCountInString(question) > maxQuestion {
			fields["open_questions"] = "每条问题最多 500 个字符。"
			break
		}
	}
	return fields
}

func ValidateSkipReason(reason string) map[string]string {
	if reason == "" {
		return map[string]string{"reason": "请说明为什么要跳过这一棒。"}
	}
	if utf8.RuneCountInString(reason) > maxSkipReason {
		return map[string]string{"reason": "原因最多 500 个字符。"}
	}
	return nil
}

func ValidWaitingReason(reason WaitingReason) bool {
	switch reason {
	case ReasonNoAgent, ReasonAgentDisabled, ReasonAgentDeleted, ReasonAgentFailed,
		ReasonNoHolder, ReasonRuntimeOffline, ReasonNoRuntime,
		ReasonRepositoryMissing, ReasonRepositoryBusy, ReasonRepositoryUnsupported,
		ReasonAdapterUnavailable, ReasonNeedsStart:
		return true
	default:
		return false
	}
}
