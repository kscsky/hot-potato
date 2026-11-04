package relay

import (
	"strings"
	"testing"
)

func TestActivate(t *testing.T) {
	tests := []struct {
		name     string
		holder   Holder
		mock     bool
		want     TurnState
		reason   WaitingReason
		needsRun bool
	}{
		{
			name:   "human holder is ready",
			holder: Holder{Kind: HolderMember, ID: "u1", Exists: true},
			want:   StateReady,
		},
		{
			name:   "departed human holder waits",
			holder: Holder{Kind: HolderMember, ID: "u1"},
			want:   StateWaiting,
			reason: ReasonNoHolder,
		},
		{
			name:     "enabled agent starts running with a run",
			holder:   Holder{Kind: HolderAgent, ID: "a1", Exists: true, Enabled: true},
			mock:     true,
			want:     StateRunning,
			needsRun: true,
		},
		{
			name:     "agent bound to an online runtime starts running",
			holder:   Holder{Kind: HolderAgent, ID: "a1", Exists: true, Enabled: true, RuntimeBound: true, RuntimeOnline: true},
			want:     StateRunning,
			needsRun: true,
		},
		{
			name:   "agent bound to an offline runtime waits",
			holder: Holder{Kind: HolderAgent, ID: "a1", Exists: true, Enabled: true, RuntimeBound: true, RuntimeOnline: false},
			want:   StateWaiting,
			reason: ReasonRuntimeOffline,
		},
		{
			name:   "unbound agent waits when mock is disabled",
			holder: Holder{Kind: HolderAgent, ID: "a1", Exists: true, Enabled: true},
			want:   StateWaiting,
			reason: ReasonNoRuntime,
		},
		{
			name:   "disabled agent waits",
			holder: Holder{Kind: HolderAgent, ID: "a1", Exists: true, Enabled: false},
			want:   StateWaiting,
			reason: ReasonAgentDisabled,
		},
		{
			name:   "deleted agent waits",
			holder: Holder{Kind: HolderAgent, ID: "a1", Exists: true, Deleted: true},
			want:   StateWaiting,
			reason: ReasonAgentDeleted,
		},
		{
			name:   "missing agent waits",
			holder: Holder{Kind: HolderAgent, ID: "a1"},
			want:   StateWaiting,
			reason: ReasonNoHolder,
		},
		{
			name:   "unassigned agent slot waits",
			holder: Holder{Kind: HolderAgent},
			want:   StateWaiting,
			reason: ReasonNoAgent,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Activate(tt.holder, Options{MockEnabled: tt.mock})
			if got.State != tt.want {
				t.Fatalf("state = %q, want %q", got.State, tt.want)
			}
			if got.Reason != tt.reason {
				t.Fatalf("reason = %q, want %q", got.Reason, tt.reason)
			}
			if got.NeedsRun != tt.needsRun {
				t.Fatalf("needsRun = %v, want %v", got.NeedsRun, tt.needsRun)
			}
		})
	}
}

func TestGuardPass(t *testing.T) {
	manager := Actor{UserID: "owner", CanManage: true}
	holder := Actor{UserID: "member"}

	tests := []struct {
		name       string
		state      TurnState
		actor      Actor
		isHolder   bool
		wantCode   string
		wantDenied bool
	}{
		{name: "holder passes ready", state: StateReady, actor: holder, isHolder: true},
		{name: "manager passes for holder", state: StateReady, actor: manager},
		{name: "stranger denied", state: StateReady, actor: Actor{UserID: "x"}, wantCode: "not_turn_holder", wantDenied: true},
		{name: "waiting turn rejected", state: StateWaiting, actor: manager, wantCode: "turn_state_changed", wantDenied: true},
		{name: "review turn rejected", state: StateReview, actor: manager, wantCode: "turn_state_changed", wantDenied: true},
		{name: "running turn rejected", state: StateRunning, actor: manager, wantCode: "turn_state_changed", wantDenied: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := GuardPass(tt.state, tt.actor, tt.isHolder)
			assertGuard(t, err, tt.wantCode, tt.wantDenied)
		})
	}
}

func TestGuardApprove(t *testing.T) {
	tests := []struct {
		name       string
		state      TurnState
		actor      Actor
		wantCode   string
		wantDenied bool
	}{
		{name: "manager approves review", state: StateReview, actor: Actor{CanManage: true}},
		{name: "issue creator approves review", state: StateReview, actor: Actor{IsIssueCreator: true}},
		{name: "plain member denied", state: StateReview, actor: Actor{}, wantCode: "not_reviewer", wantDenied: true},
		{name: "ready turn cannot be approved", state: StateReady, actor: Actor{CanManage: true}, wantCode: "turn_state_changed", wantDenied: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertGuard(t, GuardApprove(tt.state, tt.actor), tt.wantCode, tt.wantDenied)
		})
	}
}

func TestGuardAssign(t *testing.T) {
	manager := Actor{CanManage: true}
	tests := []struct {
		name       string
		state      TurnState
		actor      Actor
		wantCode   string
		wantDenied bool
	}{
		{name: "manager assigns waiting", state: StateWaiting, actor: manager},
		{name: "manager assigns ready", state: StateReady, actor: manager},
		{name: "manager reassigns review as send back", state: StateReview, actor: manager},
		{name: "member denied", state: StateWaiting, actor: Actor{}, wantCode: "forbidden", wantDenied: true},
		{name: "running cannot be assigned", state: StateRunning, actor: manager, wantCode: "turn_state_changed", wantDenied: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertGuard(t, GuardAssign(tt.state, tt.actor), tt.wantCode, tt.wantDenied)
		})
	}
}

func TestGuardSkip(t *testing.T) {
	manager := Actor{CanManage: true}
	tests := []struct {
		name       string
		state      TurnState
		actor      Actor
		wantCode   string
		wantDenied bool
	}{
		{name: "ready", state: StateReady, actor: manager},
		{name: "waiting", state: StateWaiting, actor: manager},
		{name: "review", state: StateReview, actor: manager},
		{name: "pending cannot be skipped", state: StatePending, actor: manager, wantCode: "turn_state_changed", wantDenied: true},
		{name: "done cannot be skipped", state: StateDone, actor: manager, wantCode: "turn_state_changed", wantDenied: true},
		{name: "member denied", state: StateReady, actor: Actor{}, wantCode: "forbidden", wantDenied: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertGuard(t, GuardSkip(tt.state, tt.actor), tt.wantCode, tt.wantDenied)
		})
	}
}

func TestValidateHandoff(t *testing.T) {
	tests := []struct {
		name       string
		summary    string
		nextBrief  string
		hasNext    bool
		questions  []string
		wantFields []string
	}{
		{name: "valid middle turn", summary: "Done", nextBrief: "Continue", hasNext: true},
		{name: "valid last turn", summary: "Done", hasNext: false},
		{name: "missing summary", nextBrief: "Continue", hasNext: true, wantFields: []string{"summary"}},
		{name: "missing next brief", summary: "Done", hasNext: true, wantFields: []string{"next_brief"}},
		{name: "long summary", summary: strings.Repeat("s", 4001), nextBrief: "x", hasNext: true, wantFields: []string{"summary"}},
		{name: "long next brief", summary: "Done", nextBrief: strings.Repeat("n", 2001), hasNext: true, wantFields: []string{"next_brief"}},
		{name: "long question", summary: "Done", nextBrief: "x", hasNext: true, questions: []string{strings.Repeat("q", 501)}, wantFields: []string{"open_questions"}},
		{name: "too many questions", summary: "Done", nextBrief: "x", hasNext: true, questions: make([]string, 51), wantFields: []string{"open_questions"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fields := ValidateHandoff(tt.summary, tt.nextBrief, tt.hasNext, tt.questions)
			if len(fields) != len(tt.wantFields) {
				t.Fatalf("fields = %v, want %v", fields, tt.wantFields)
			}
			for _, name := range tt.wantFields {
				if _, ok := fields[name]; !ok {
					t.Fatalf("missing field error %q in %v", name, fields)
				}
			}
		})
	}
}

func TestValidateSkipReason(t *testing.T) {
	if fields := ValidateSkipReason(""); fields["reason"] == "" {
		t.Fatal("empty reason must be rejected")
	}
	if fields := ValidateSkipReason("blocked on legal"); fields != nil {
		t.Fatal("valid reason must pass")
	}
}

func assertGuard(t *testing.T, err error, wantCode string, wantDenied bool) {
	t.Helper()
	if !wantDenied {
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		return
	}
	guardErr, ok := err.(*GuardError)
	if !ok {
		t.Fatalf("expected GuardError, got %T (%v)", err, err)
	}
	if guardErr.Code != wantCode {
		t.Fatalf("code = %q, want %q", guardErr.Code, wantCode)
	}
}
