package runner

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"hotpotato/api/internal/service"
	"hotpotato/api/internal/store"
	"hotpotato/api/internal/testutil"
)

type fixedRunner struct {
	result Result
	err    error
}

func (f fixedRunner) Run(context.Context, Request) (Result, error) {
	return f.result, f.err
}

type fixture struct {
	db     *store.Store
	issues *service.Issues
	actor  service.Actor
	wsID   string
	agent  string
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	db := testutil.OpenTestStore(t)
	ctx := context.Background()

	user, err := db.CreateUser(ctx, db.Pool, "worker@example.com", "unused-hash", "Worker Test")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	workspace, err := db.CreateWorkspace(ctx, db.Pool, "Worker Lab", "worker-lab", user.ID)
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	if err := db.CreateMembership(ctx, db.Pool, workspace.ID, user.ID, "owner"); err != nil {
		t.Fatalf("create membership: %v", err)
	}
	agent, err := db.CreateAgent(ctx, db.Pool, workspace.ID, "Mash", "potato", "", "", nil, user.ID, user.ID, "claude")
	if err != nil {
		t.Fatalf("create agent: %v", err)
	}
	return fixture{
		db:     db,
		issues: service.NewIssues(db, true),
		actor:  service.Actor{UserID: user.ID, DisplayName: user.DisplayName, CanManage: true},
		wsID:   workspace.ID,
		agent:  agent.ID,
	}
}

func (f fixture) createAgentIssue(t *testing.T, title string) (string, string) {
	t.Helper()
	ctx := context.Background()
	issueID, err := f.issues.Create(ctx, f.wsID, f.actor, service.CreateIssueInput{
		Title: title,
		Turns: []service.CreateTurnInput{
			{HolderKind: "agent", HolderID: f.agent, Title: "Do the work"},
		},
	})
	if err != nil {
		t.Fatalf("create issue: %v", err)
	}
	detail, err := f.issues.Get(ctx, f.wsID, issueID)
	if err != nil {
		t.Fatalf("get issue: %v", err)
	}
	return issueID, detail.Turns[0].Turn.ID
}

func startWorker(t *testing.T, db *store.Store, r Runner, cfg Config) func() {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	worker := NewWorker(db, r, logger, cfg)
	done := make(chan struct{})
	go func() {
		defer close(done)
		worker.Run(ctx)
	}()
	return func() {
		cancel()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
		}
	}
}

func waitForTurnState(t *testing.T, f fixture, issueID, turnID, state string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		detail, err := f.issues.Get(context.Background(), f.wsID, issueID)
		if err != nil {
			t.Fatalf("get issue: %v", err)
		}
		for _, turn := range detail.Turns {
			if turn.Turn.ID == turnID && turn.Turn.State == state {
				return
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("turn %s did not reach %s within %s", turnID, state, timeout)
}

func TestWorkerSuccessCreatesReview(t *testing.T) {
	f := newFixture(t)
	issueID, turnID := f.createAgentIssue(t, "Success route")

	stop := startWorker(t, f.db, fixedRunner{
		result: Result{Summary: "Delivered the work.", OpenQuestions: []string{}},
	}, DefaultConfig())
	defer stop()

	waitForTurnState(t, f, issueID, turnID, "review", 5*time.Second)

	handoff, err := f.db.LatestHandoffForTurn(context.Background(), f.db.Pool, turnID)
	if err != nil {
		t.Fatalf("handoff: %v", err)
	}
	if handoff.AcceptedAt != nil {
		t.Fatal("agent handoff must not be accepted automatically")
	}
}

func TestWorkerRetriesThenWaits(t *testing.T) {
	f := newFixture(t)
	issueID, turnID := f.createAgentIssue(t, "Failure route")

	cfg := DefaultConfig()
	cfg.PollInterval = 20 * time.Millisecond
	cfg.RetryDelay = 10 * time.Millisecond
	cfg.MaxAttempts = 2

	stop := startWorker(t, f.db, fixedRunner{
		err: &Failure{Code: "mock_failure", Message: "The mock failed."},
	}, cfg)
	defer stop()

	waitForTurnState(t, f, issueID, turnID, "waiting", 5*time.Second)

	detail, err := f.issues.Get(context.Background(), f.wsID, issueID)
	if err != nil {
		t.Fatal(err)
	}
	reason := detail.Turns[0].Turn.WaitingReason
	if reason == nil || *reason != "agent_failed" {
		t.Fatalf("waiting reason = %v, want agent_failed", reason)
	}

	var attempts, failed int
	if err := f.db.Pool.QueryRow(context.Background(), `
		SELECT count(*), count(*) FILTER (WHERE status = 'failed')
		FROM runs WHERE turn_id = $1::uuid
	`, turnID).Scan(&attempts, &failed); err != nil {
		t.Fatal(err)
	}
	if attempts != 2 || failed != 2 {
		t.Fatalf("attempts = %d, failed = %d; want 2/2", attempts, failed)
	}
}

func TestClaimIsExclusive(t *testing.T) {
	f := newFixture(t)
	issueA, _ := f.createAgentIssue(t, "Claim A")
	issueB, _ := f.createAgentIssue(t, "Claim B")

	runIDs := map[string]bool{}
	rows, err := f.db.Pool.Query(context.Background(), `
		SELECT id::text FROM runs WHERE issue_id IN ($1::uuid, $2::uuid)
	`, issueA, issueB)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		runIDs[id] = true
	}
	rows.Close()
	if len(runIDs) != 2 {
		t.Fatalf("expected two queued runs, got %d", len(runIDs))
	}

	var mu sync.Mutex
	var claimed []string
	var waitGroup sync.WaitGroup
	for range 2 {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			runCtx, err := f.db.ClaimRun(context.Background())
			if err != nil {
				t.Errorf("claim: %v", err)
				return
			}
			if runCtx != nil {
				mu.Lock()
				claimed = append(claimed, runCtx.RunID)
				mu.Unlock()
			}
		}()
	}
	waitGroup.Wait()

	if len(claimed) != 2 || claimed[0] == claimed[1] {
		t.Fatalf("claimed runs = %v, want two distinct runs", claimed)
	}
	for _, id := range claimed {
		if !runIDs[id] {
			t.Fatalf("claimed an unexpected run %s", id)
		}
	}

	extra, err := f.db.ClaimRun(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if extra != nil {
		t.Fatalf("third claim returned a run: %+v", extra)
	}
}

func TestStaleRunRecovered(t *testing.T) {
	f := newFixture(t)
	issueID, turnID := f.createAgentIssue(t, "Stale route")

	claimed, err := f.db.ClaimRun(context.Background())
	if err != nil || claimed == nil {
		t.Fatalf("claim: %v / %+v", err, claimed)
	}
	if _, err := f.db.Pool.Exec(context.Background(), `
		UPDATE runs SET heartbeat_at = now() - interval '2 minutes' WHERE id = $1::uuid
	`, claimed.RunID); err != nil {
		t.Fatal(err)
	}

	cfg := DefaultConfig()
	cfg.PollInterval = 20 * time.Millisecond
	cfg.RetryDelay = 10 * time.Millisecond
	cfg.LeaseTimeout = time.Second

	stop := startWorker(t, f.db, fixedRunner{
		result: Result{Summary: "Recovered and delivered.", OpenQuestions: []string{}},
	}, cfg)
	defer stop()

	waitForTurnState(t, f, issueID, turnID, "review", 5*time.Second)

	var status, errorCode string
	if err := f.db.Pool.QueryRow(context.Background(), `
		SELECT status, COALESCE(error_code, '') FROM runs WHERE id = $1::uuid
	`, claimed.RunID).Scan(&status, &errorCode); err != nil {
		t.Fatal(err)
	}
	if status != "failed" || errorCode != "worker_lost" {
		t.Fatalf("stale run = %s/%s, want failed/worker_lost", status, errorCode)
	}
}
