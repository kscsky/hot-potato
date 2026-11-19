package httpapi

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"hotpotato/api/internal/config"
	"hotpotato/api/internal/mailer"
	"hotpotato/api/internal/realtime"
	"hotpotato/api/internal/runner"
	"hotpotato/api/internal/service"
	"hotpotato/api/internal/storage"
	"hotpotato/api/internal/store"
	"hotpotato/api/internal/testutil"
)

type instantRunner struct{}

func (instantRunner) Run(_ context.Context, req runner.Request) (runner.Result, error) {
	next := ""
	if req.HasNext {
		next = "Continue from the instant mock handoff."
	}
	return runner.Result{
		Summary:   "Mock delivery for " + req.TurnTitle,
		NextBrief: next,
	}, nil
}

type testEnv struct {
	t            *testing.T
	base         string
	store        *store.Store
	execution    *service.Execution
	issues       *service.Issues
	autopilots   *service.Autopilots
	integrations *service.Integrations
	artifacts    *service.Artifacts
	channels     *service.Channels
}

func newTestEnv(t *testing.T) *testEnv {
	return newTestEnvWithConfig(t, nil)
}

func newTestEnvWithConfig(t *testing.T, mutate func(*config.Config)) *testEnv {
	t.Helper()
	db := testutil.OpenTestStore(t)

	cfg := config.Config{
		Env:           "test",
		WebOrigin:     "http://localhost:3000",
		SessionSecret: []byte(strings.Repeat("s", 32)),
		Release:       "test-release",
		InstanceID:    "test-instance",
	}
	if mutate != nil {
		mutate(&cfg)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	hub := realtime.NewHub()
	emailer := service.Emailer{
		Sender:         &mailer.Recorder{},
		PublicURL:      "http://localhost:3000",
		ExposeDevLinks: true,
	}
	auth := service.NewAuth(db, cfg.SessionSecret)
	auth.Email = emailer
	auth.AutoVerifyEmail = cfg.AutoVerifyEmails
	accounts := service.NewAccounts(db)
	accounts.Email = emailer
	invitations := service.NewInvitations(db)
	invitations.Email = emailer
	objectStorage, err := storage.New("local", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	artifacts := service.NewArtifacts(db, objectStorage)
	issues := service.NewIssues(db, true)
	knowledgeService := service.NewKnowledge(db)
	memoryIndex := service.NewMemoryIndex(db)
	if cfg.EmbeddingEnabled {
		memoryIndex.Embedder = service.NewOpenAIEmbedder(
			cfg.EmbeddingBaseURL, cfg.EmbeddingAPIKey, cfg.EmbeddingModel,
			cfg.EmbeddingDimensions, cfg.EmbeddingBatchSize, cfg.EmbeddingTimeout,
			cfg.EmbeddingSendDimensions,
		)
	}
	knowledgeService.Memory = memoryIndex
	playbooks := service.NewPlaybooks(db, issues)
	autopilots := service.NewAutopilots(db, playbooks)
	integrations := service.NewIntegrations(db, cfg.SessionSecret, cfg.WebOrigin)
	deps := Dependencies{
		DB:           db,
		Store:        db,
		Hub:          hub,
		Auth:         auth,
		Accounts:     accounts,
		Invitations:  invitations,
		Workspaces:   service.NewWorkspaces(db),
		Agents:       service.NewAgents(db),
		Issues:       issues,
		Squads:       service.NewSquads(db),
		Playbooks:    playbooks,
		Projects:     service.NewProjects(db),
		Autopilots:   autopilots,
		Integrations: integrations,
		IssueLinks:   service.NewIssueLinks(db),
		Knowledge:    knowledgeService,
		Skills:       service.NewSkills(db),
		Usage:        service.NewUsage(db),
		MCP:          service.NewMCP(db, cfg.SessionSecret),
		Repositories: service.NewRepositories(db),
		Artifacts:    artifacts,
	}
	execution := service.NewExecution(db)
	execution.Playbooks = playbooks
	deps.Runtimes = service.NewRuntimes(db)
	deps.Execution = execution
	invocations := service.NewInvocations(db)
	deps.Invocations = invocations
	deps.Triggers = service.NewTriggerEndpoints(db, invocations, cfg.SessionSecret)
	channels := service.NewChannels(db, invocations, cfg.SessionSecret)
	if cfg.SlackAPIBase != "" {
		channels.SlackAPIBase = cfg.SlackAPIBase
	}
	if cfg.TelegramAPIBase != "" {
		channels.TelegramBase = cfg.TelegramAPIBase
	}
	if cfg.LarkAPIBase != "" {
		channels.LarkBase = cfg.LarkAPIBase
	}
	channels.InstanceID = "test-channel-poller"
	deps.Channels = channels
	tokens := service.NewTokens(db)
	deps.Tokens = tokens
	deps.CLI = service.NewCLI(db, tokens, cfg.WebOrigin)
	deps.Devices = service.NewDevices(db)
	deps.Storage = service.NewStorageService(db, "local", objectStorage)
	deps.VCS = service.NewVCS(
		db, cfg.SessionSecret, cfg.GitHubClientID, cfg.GitHubClientSecret,
		cfg.GitHubWebhookSecret, cfg.GitHubAPIBase, cfg.GitHubOAuthBase,
		cfg.PublicURL, cfg.WebOrigin,
	)
	deps.SaaS = service.NewOrganizations(
		db, service.NewWorkspaces(db), auth, cfg.SessionSecret,
		cfg.PublicURL, cfg.WebOrigin, cfg.BillingPortalURL, cfg.BillingWebhookSecret,
	)
	deps.SaaS.StripeSecretKey = cfg.StripeSecretKey
	deps.SaaS.StripeWebhookSecret = cfg.StripeWebhookSecret
	deps.SaaS.StripeAPIBase = cfg.StripeAPIBase
	deps.SaaS.PriceTeam = cfg.StripePriceTeam
	deps.SaaS.PriceEnterprise = cfg.StripePriceEnterprise
	issues.EntitlementCheck = func(ctx context.Context, workspaceID string) error {
		return deps.SaaS.CheckWorkspaceEntitlement(ctx, workspaceID, "run")
	}
	deps.Chat = service.NewChat(db, invocations)
	execution.Replier = channels
	deps.Comments = service.NewComments(db)
	deps.Clarifications = service.NewClarifications(db, issues, invocations)
	execution.AutoPreflight = deps.Clarifications.AutoPreflightRecovered
	execution.ManualGateActive = func() bool { return !issues.MockEnabled }
	deps.Inbox = service.NewInbox(db)
	deps.Notifications = service.NewNotifications(db)
	server := httptest.NewServer(New(cfg, deps, logger).Handler())
	t.Cleanup(server.Close)

	publisher := realtime.NewPublisher(db, hub, logger)
	publisherCtx, cancelPublisher := context.WithCancel(context.Background())
	go publisher.Run(publisherCtx)
	t.Cleanup(cancelPublisher)

	return &testEnv{
		t: t, base: server.URL, store: db, execution: execution,
		issues:     issues,
		autopilots: autopilots, integrations: integrations, artifacts: artifacts,
		channels: channels,
	}
}

func (e *testEnv) startWorker(r runner.Runner) {
	e.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	worker := runner.NewWorker(e.store, r, logger, runner.DefaultConfig())
	done := make(chan struct{})
	go func() {
		defer close(done)
		worker.Run(ctx)
	}()
	e.t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
		}
	})
}

func (e *testEnv) client() *apiClient {
	jar, err := cookiejar.New(nil)
	if err != nil {
		e.t.Fatal(err)
	}
	// A streaming client must not inherit a test timeout.
	return &apiClient{t: e.t, base: e.base, http: &http.Client{Jar: jar}}
}

type apiClient struct {
	t    *testing.T
	base string
	http *http.Client
	csrf string
}

type testEnvelope struct {
	Data  json.RawMessage `json:"data"`
	Error *ErrorBody      `json:"error"`
}

func (c *apiClient) raw(
	method, path string,
	body any,
	csrf string,
	headers map[string]string,
) (int, testEnvelope) {
	c.t.Helper()
	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			c.t.Fatal(err)
		}
		reader = bytes.NewReader(payload)
	}
	req, err := http.NewRequest(method, c.base+path, reader)
	if err != nil {
		c.t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}

	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		c.t.Fatal(err)
	}

	var envelope testEnvelope
	if err := json.Unmarshal(raw, &envelope); err != nil {
		c.t.Fatalf("%s %s status %d: decode %s: %v", method, path, res.StatusCode, raw, err)
	}
	return res.StatusCode, envelope
}

func (c *apiClient) do(
	method, path string,
	body any,
	csrf string,
	headers map[string]string,
	wantStatus int,
	out any,
) *ErrorBody {
	c.t.Helper()
	status, envelope := c.raw(method, path, body, csrf, headers)
	if status != wantStatus {
		payload, _ := json.Marshal(envelope)
		c.t.Fatalf("%s %s status = %d, want %d, body = %s", method, path, status, wantStatus, payload)
	}
	if envelope.Error != nil {
		return envelope.Error
	}
	if out != nil {
		if err := json.Unmarshal(envelope.Data, out); err != nil {
			c.t.Fatalf("%s %s: decode data: %v", method, path, err)
		}
	}
	return nil
}

func (c *apiClient) register(email string) meResponse {
	c.t.Helper()
	me := c.registerUnverified(email)
	if me.DevVerificationURL == "" {
		c.t.Fatal("register response did not include a development verification link")
	}
	c.verifyEmailToken(tokenFromURL(c.t, me.DevVerificationURL))
	me.User.EmailVerified = true
	return me
}

func (c *apiClient) registerUnverified(email string) meResponse {
	c.t.Helper()
	var me meResponse
	c.do("POST", "/api/auth/register", map[string]any{
		"email": email, "password": "correct-horse-1", "display_name": "Test User",
	}, "", nil, http.StatusCreated, &me)
	c.csrf = me.CSRFToken
	return me
}

func (c *apiClient) verifyEmailToken(token string) {
	c.t.Helper()
	c.do("POST", "/api/auth/verify-email", map[string]any{"token": token}, "", nil, http.StatusOK, nil)
}

func tokenFromURL(t *testing.T, raw string) string {
	t.Helper()
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse link %q: %v", raw, err)
	}
	token := parsed.Query().Get("token")
	if token == "" {
		t.Fatalf("link %q has no token", raw)
	}
	return token
}

func (c *apiClient) createWorkspace(name, slug string) workspaceDTO {
	c.t.Helper()
	var workspace workspaceDTO
	c.do("POST", "/api/workspaces", map[string]any{"name": name, "slug": slug}, c.csrf, nil, http.StatusCreated, &workspace)
	return workspace
}

func (c *apiClient) createAgent(workspaceID, name string) agentDTO {
	c.t.Helper()
	return c.createAgentFor(workspaceID, name, "")
}

func (c *apiClient) createAgentFor(workspaceID, name, ownerID string) agentDTO {
	c.t.Helper()
	var agent agentDTO
	body := map[string]any{"name": name}
	if ownerID != "" {
		body["owner_user_id"] = ownerID
	}
	c.do("POST", "/api/workspaces/"+workspaceID+"/agents", body, c.csrf, nil, http.StatusCreated, &agent)
	return agent
}

func (c *apiClient) createIssue(workspaceID string, req createIssueRequest, headers map[string]string) issueDetailDTO {
	c.t.Helper()
	var detail issueDetailDTO
	c.do("POST", "/api/workspaces/"+workspaceID+"/issues", req, c.csrf, headers, http.StatusCreated, &detail)
	return detail
}

func (c *apiClient) getIssue(workspaceID, issueID string) issueDetailDTO {
	c.t.Helper()
	var detail issueDetailDTO
	c.do("GET", "/api/workspaces/"+workspaceID+"/issues/"+issueID, nil, "", nil, http.StatusOK, &detail)
	return detail
}

func (c *apiClient) waitForTurn(workspaceID, issueID, turnID, state string) issueDetailDTO {
	c.t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	var last issueDetailDTO
	for time.Now().Before(deadline) {
		last = c.getIssue(workspaceID, issueID)
		for _, turn := range last.Turns {
			if turn.ID == turnID && turn.State == state {
				return last
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	c.t.Fatalf("turn %s did not reach %q; last states: %s", turnID, state, turnStates(last))
	return last
}

func turnStates(detail issueDetailDTO) string {
	states := make([]string, 0, len(detail.Turns))
	for _, turn := range detail.Turns {
		states = append(states, fmt.Sprintf("%d:%s", turn.Position, turn.State))
	}
	return strings.Join(states, ",")
}

func TestAuthCSRFAndWorkspaceIsolation(t *testing.T) {
	env := newTestEnv(t)
	clientA := env.client()
	meA := clientA.register("a@example.com")

	missing := clientA.do("POST", "/api/workspaces", map[string]any{"name": "No Token"}, "", nil, http.StatusForbidden, nil)
	if missing.Code != "csrf_invalid" {
		t.Fatalf("missing CSRF code = %q", missing.Code)
	}

	workspace := clientA.createWorkspace("Spud Lab", "spud-lab")
	if workspace.Role != "owner" {
		t.Fatalf("role = %q, want owner", workspace.Role)
	}

	var me meResponse
	clientA.do("GET", "/api/me", nil, "", nil, http.StatusOK, &me)
	foundSpud := false
	for _, membership := range me.Memberships {
		if membership.WorkspaceSlug == "spud-lab" {
			foundSpud = true
		}
	}
	if len(me.Memberships) != 2 || !foundSpud {
		t.Fatalf("unexpected memberships: %+v", me.Memberships)
	}

	clientB := env.client()
	clientB.register("b@example.com")
	cross := clientB.do("GET", "/api/workspaces/"+workspace.ID, nil, "", nil, http.StatusNotFound, nil)
	if cross.Code != "workspace_not_found" {
		t.Fatalf("cross tenant code = %q", cross.Code)
	}
	clientB.do("GET", "/api/workspaces/"+workspace.ID+"/agents", nil, "", nil, http.StatusNotFound, nil)
	clientB.do("GET", "/api/workspaces/"+workspace.ID+"/issues", nil, "", nil, http.StatusNotFound, nil)

	clientA.do("POST", "/api/auth/logout", nil, clientA.csrf, nil, http.StatusOK, nil)
	clientA.do("GET", "/api/me", nil, "", nil, http.StatusUnauthorized, nil)
	_ = meA
}

func TestCodeAcceptanceDoesNotAdvanceRoute(t *testing.T) {
	env := newTestEnv(t)
	env.startWorker(instantRunner{})
	client := env.client()
	me := client.register("code-review@example.com")
	workspace := client.createWorkspace("Code Review Lab", "code-review-lab")
	agent := client.createAgent(workspace.ID, "Coder")
	repository := client.createRepository(workspace.ID, map[string]any{
		"name": "hot-potato", "provider": "local", "default_branch": "main",
	})

	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title:        "Review code separately",
		RepositoryID: repository.ID,
		Turns: []createTurnRequest{
			{HolderKind: "agent", HolderID: agent.ID, Title: "Implement"},
			{HolderKind: "member", HolderID: me.User.ID, Title: "Release"},
		},
	}, nil)
	client.waitForTurn(workspace.ID, issue.Issue.ID, issue.Turns[0].ID, "review")

	var accepted issueDetailDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+"/turns/"+issue.Turns[0].ID+"/accept-code",
		nil, client.csrf, nil, http.StatusOK, &accepted)
	if accepted.Turns[0].State != "review" || accepted.Turns[1].State != "pending" {
		t.Fatalf("code acceptance advanced the route: %s", turnStates(accepted))
	}
	if accepted.Turns[0].Handoff == nil || accepted.Turns[0].Handoff.CodeAcceptedAt == nil {
		t.Fatal("code acceptance timestamp missing")
	}
	if accepted.Turns[0].Handoff.AcceptedAt != nil {
		t.Fatal("code acceptance must not accept the handoff")
	}
	firstAcceptedAt := *accepted.Turns[0].Handoff.CodeAcceptedAt

	var repeated issueDetailDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+"/turns/"+issue.Turns[0].ID+"/accept-code",
		nil, client.csrf, nil, http.StatusOK, &repeated)
	if repeated.Turns[0].Handoff.CodeAcceptedAt == nil ||
		!repeated.Turns[0].Handoff.CodeAcceptedAt.Equal(firstAcceptedAt) {
		t.Fatal("repeated code acceptance must be idempotent")
	}

	approved := client.approve(workspace.ID, issue.Issue.ID, issue.Turns[0].ID)
	if approved.Turns[0].Handoff.CodeAcceptedAt == nil {
		t.Fatal("code acceptance must survive handoff approval")
	}
	codeActivities := 0
	for _, activity := range approved.Activities {
		if activity.Verb == "turn.code_approved" {
			codeActivities++
		}
	}
	if codeActivities != 1 {
		t.Fatalf("code approval activities = %d, want 1", codeActivities)
	}
}

func TestRelayLoop(t *testing.T) {
	env := newTestEnv(t)
	env.startWorker(instantRunner{})
	client := env.client()
	me := client.register("relay@example.com")
	workspace := client.createWorkspace("Relay Lab", "relay-lab")
	mash := client.createAgent(workspace.ID, "Mash")
	fry := client.createAgent(workspace.ID, "Fry")

	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title: "Release the Q3 report",
		Turns: []createTurnRequest{
			{HolderKind: "agent", HolderID: mash.ID, Title: "Draft the plan"},
			{HolderKind: "member", HolderID: me.User.ID, Title: "Review the plan"},
			{HolderKind: "agent", HolderID: fry.ID, Title: "Ship the report"},
		},
	}, nil)
	if issue.CurrentTurnID == nil || issue.Turns[0].State != "running" {
		t.Fatalf("expected the agent turn running, got %s", turnStates(issue))
	}

	review := client.waitForTurn(workspace.ID, issue.Issue.ID, issue.Turns[0].ID, "review")
	if review.Turns[0].Handoff == nil {
		t.Fatal("agent handoff missing")
	}
	if review.Turns[0].Handoff.AcceptedAt != nil {
		t.Fatal("agent handoff must wait for human approval")
	}

	approved := client.approve(workspace.ID, issue.Issue.ID, issue.Turns[0].ID)
	if approved.Turns[1].State != "ready" || approved.Turns[0].State != "done" {
		t.Fatalf("states after approve: %s", turnStates(approved))
	}

	passed := client.pass(workspace.ID, issue.Issue.ID, issue.Turns[1].ID, passRequest{
		Summary:   "Reviewed and corrected the numbers.",
		NextBrief: "Publish with the corrected figures.",
	})
	if passed.Turns[2].State != "running" {
		t.Fatalf("states after pass: %s", turnStates(passed))
	}
	if passed.Turns[2].Brief != "Publish with the corrected figures." {
		t.Fatalf("next brief not applied: %q", passed.Turns[2].Brief)
	}

	client.waitForTurn(workspace.ID, issue.Issue.ID, issue.Turns[2].ID, "review")
	done := client.approve(workspace.ID, issue.Issue.ID, issue.Turns[2].ID)
	if done.Issue.Status != "done" || done.CurrentTurnID != nil {
		t.Fatalf("issue not complete: %s / %v", done.Issue.Status, done.CurrentTurnID)
	}

	verbs := map[string]bool{}
	for _, activity := range done.Activities {
		verbs[activity.Verb] = true
	}
	for _, want := range []string{"issue.created", "turn.review_requested", "turn.approved", "turn.passed", "issue.completed"} {
		if !verbs[want] {
			t.Fatalf("missing activity %q in %v", want, verbs)
		}
	}

	waiting := client.createIssue(workspace.ID, createIssueRequest{
		Title: "Waiting route",
		Turns: []createTurnRequest{{HolderKind: "agent", HolderID: "", Title: "Nobody yet"}},
	}, nil)
	if waiting.Turns[0].State != "waiting" || waiting.Turns[0].WaitingReason == nil || *waiting.Turns[0].WaitingReason != "no_agent" {
		t.Fatalf("expected no_agent waiting, got %s / %v", waiting.Turns[0].State, waiting.Turns[0].WaitingReason)
	}
	assigned := client.assign(workspace.ID, waiting.Issue.ID, waiting.Turns[0].ID, assignRequest{HolderKind: "agent", HolderID: mash.ID})
	if assigned.Turns[0].State != "running" {
		t.Fatalf("expected running after assign, got %s", assigned.Turns[0].State)
	}
	client.waitForTurn(workspace.ID, waiting.Issue.ID, waiting.Turns[0].ID, "review")
	skipped := client.skip(workspace.ID, waiting.Issue.ID, waiting.Turns[0].ID, "Demo cleanup")
	if skipped.Issue.Status != "done" || skipped.Turns[0].State != "skipped" {
		t.Fatalf("skip result: %s / %s", skipped.Issue.Status, skipped.Turns[0].State)
	}

	race := client.createIssue(workspace.ID, createIssueRequest{
		Title: "Race the pass",
		Turns: []createTurnRequest{{HolderKind: "member", HolderID: me.User.ID, Title: "Only turn"}},
	}, nil)
	statuses := make([]int, 0, 2)
	var mu sync.Mutex
	var waitGroup sync.WaitGroup
	for range 2 {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			status, envelope := client.raw("POST",
				"/api/workspaces/"+workspace.ID+"/issues/"+race.Issue.ID+"/turns/"+race.Turns[0].ID+"/pass",
				passRequest{Summary: "first"}, client.csrf, nil)
			mu.Lock()
			statuses = append(statuses, status)
			if status == http.StatusConflict && (envelope.Error == nil || envelope.Error.Code != "turn_state_changed") {
				t.Errorf("conflict error code = %+v", envelope.Error)
			}
			mu.Unlock()
		}()
	}
	waitGroup.Wait()
	if len(statuses) != 2 || !((statuses[0] == 200 && statuses[1] == 409) || (statuses[0] == 409 && statuses[1] == 200)) {
		t.Fatalf("race statuses = %v, want one 200 and one 409", statuses)
	}
}

func TestIdempotencyReplay(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	me := client.register("idem@example.com")
	workspace := client.createWorkspace("Idem Lab", "idem-lab")

	headers := map[string]string{"Idempotency-Key": "create-once"}
	request := createIssueRequest{
		Title: "Only created once",
		Turns: []createTurnRequest{{HolderKind: "member", HolderID: me.User.ID, Title: "One"}},
	}
	first := client.createIssue(workspace.ID, request, headers)
	second := client.createIssue(workspace.ID, request, headers)
	if first.Issue.ID != second.Issue.ID {
		t.Fatalf("idempotent replay created a different issue: %s vs %s", first.Issue.ID, second.Issue.ID)
	}

	body := map[string]any{"title": "A different request", "turns": []any{}}
	status, envelope := client.raw("POST", "/api/workspaces/"+workspace.ID+"/issues", body, client.csrf, headers)
	if status != http.StatusConflict || envelope.Error == nil || envelope.Error.Code != "idempotency_key_reused" {
		t.Fatalf("key reuse = %d %+v", status, envelope.Error)
	}
}

func TestAgentDisabledAndDeletedStopTurns(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	client.register("agent-state@example.com")
	workspace := client.createWorkspace("Agent State Lab", "agent-state-lab")
	agent := client.createAgent(workspace.ID, "Mash")
	agentPath := "/api/workspaces/" + workspace.ID + "/agents/" + agent.ID

	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title: "Agent stops mid-route",
		Turns: []createTurnRequest{
			{HolderKind: "agent", HolderID: agent.ID, Title: "Run first"},
		},
	}, nil)
	if issue.Turns[0].State != "running" {
		t.Fatalf("expected running, got %s", issue.Turns[0].State)
	}

	var disabled agentDTO
	client.do("PATCH", agentPath, map[string]any{"enabled": false}, client.csrf, nil, http.StatusOK, &disabled)
	if disabled.Enabled {
		t.Fatal("agent should be disabled")
	}

	detail := client.getIssue(workspace.ID, issue.Issue.ID)
	reason := detail.Turns[0].WaitingReason
	if detail.Turns[0].State != "waiting" || reason == nil || *reason != "agent_disabled" {
		t.Fatalf("expected waiting/agent_disabled, got %s/%v", detail.Turns[0].State, reason)
	}

	var runStatus string
	if err := env.store.Pool.QueryRow(context.Background(), `
		SELECT status FROM runs WHERE turn_id = $1::uuid
	`, issue.Turns[0].ID).Scan(&runStatus); err != nil {
		t.Fatalf("run status: %v", err)
	}
	if runStatus != "cancelled" {
		t.Fatalf("queued run status = %s, want cancelled", runStatus)
	}

	rejected := client.do("POST", "/api/workspaces/"+workspace.ID+"/issues", createIssueRequest{
		Title: "Disabled agent cannot be attached",
		Turns: []createTurnRequest{
			{HolderKind: "agent", HolderID: agent.ID, Title: "Nope"},
		},
	}, client.csrf, nil, http.StatusBadRequest, nil)
	if rejected == nil || rejected.Fields["turns[0].holder_id"] == "" {
		t.Fatalf("disabled agent selection = %+v", rejected)
	}

	var enabled agentDTO
	client.do("PATCH", agentPath, map[string]any{"enabled": true}, client.csrf, nil, http.StatusOK, &enabled)

	second := client.createIssue(workspace.ID, createIssueRequest{
		Title: "Agent deleted mid-route",
		Turns: []createTurnRequest{
			{HolderKind: "agent", HolderID: agent.ID, Title: "Run first"},
		},
	}, nil)
	if second.Turns[0].State != "running" {
		t.Fatalf("expected running, got %s", second.Turns[0].State)
	}

	client.do("DELETE", agentPath, nil, client.csrf, nil, http.StatusOK, nil)
	detail = client.getIssue(workspace.ID, second.Issue.ID)
	reason = detail.Turns[0].WaitingReason
	if detail.Turns[0].State != "waiting" || reason == nil || *reason != "agent_deleted" {
		t.Fatalf("expected waiting/agent_deleted, got %s/%v", detail.Turns[0].State, reason)
	}

	var agents agentsResponse
	client.do("GET", "/api/workspaces/"+workspace.ID+"/agents", nil, "", nil, http.StatusOK, &agents)
	for _, item := range agents.Agents {
		if item.ID == agent.ID {
			t.Fatal("deleted agent still appears in the roster")
		}
	}
}

func TestIssueEventsStream(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	me := client.register("sse@example.com")
	workspace := client.createWorkspace("SSE Lab", "sse-lab")
	agent := client.createAgent(workspace.ID, "Mash")

	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title: "Stream the handoff",
		Turns: []createTurnRequest{
			{HolderKind: "agent", HolderID: agent.ID, Title: "Agent first"},
			{HolderKind: "member", HolderID: me.User.ID, Title: "Human review"},
		},
	}, nil)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	url := client.base + "/api/workspaces/" + workspace.ID + "/issues/" + issue.Issue.ID + "/events"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := client.http.Do(req)
	if err != nil {
		t.Fatalf("open event stream: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("event stream status = %d", res.StatusCode)
	}

	scanner := bufio.NewScanner(res.Body)
	snapshot := readSSEData(t, scanner)
	if snapshot["type"] != "snapshot" {
		t.Fatalf("first event type = %v, want snapshot", snapshot["type"])
	}

	env.startWorker(instantRunner{})

	review := readSSEData(t, scanner)
	if review["type"] != "turn.review_requested" {
		t.Fatalf("live event type = %v, want turn.review_requested", review["type"])
	}
	if review["issue_id"] != issue.Issue.ID {
		t.Fatalf("event issue = %v", review["issue_id"])
	}
}

func readSSEData(t *testing.T, scanner *bufio.Scanner) map[string]any {
	t.Helper()
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		var payload map[string]any
		if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &payload); err != nil {
			t.Fatalf("decode SSE data: %v", err)
		}
		return payload
	}
	t.Fatalf("event stream ended: %v", scanner.Err())
	return nil
}

func (c *apiClient) approve(workspaceID, issueID, turnID string) issueDetailDTO {
	c.t.Helper()
	var detail issueDetailDTO
	c.do("POST", "/api/workspaces/"+workspaceID+"/issues/"+issueID+"/turns/"+turnID+"/approve", nil, c.csrf, nil, http.StatusOK, &detail)
	return detail
}

func (c *apiClient) pass(workspaceID, issueID, turnID string, req passRequest) issueDetailDTO {
	c.t.Helper()
	var detail issueDetailDTO
	c.do("POST", "/api/workspaces/"+workspaceID+"/issues/"+issueID+"/turns/"+turnID+"/pass", req, c.csrf, nil, http.StatusOK, &detail)
	return detail
}

func (c *apiClient) assign(workspaceID, issueID, turnID string, req assignRequest) issueDetailDTO {
	c.t.Helper()
	var detail issueDetailDTO
	c.do("POST", "/api/workspaces/"+workspaceID+"/issues/"+issueID+"/turns/"+turnID+"/assign", req, c.csrf, nil, http.StatusOK, &detail)
	return detail
}

func (c *apiClient) skip(workspaceID, issueID, turnID, reason string) issueDetailDTO {
	c.t.Helper()
	var detail issueDetailDTO
	c.do("POST", "/api/workspaces/"+workspaceID+"/issues/"+issueID+"/turns/"+turnID+"/skip", skipRequest{Reason: reason}, c.csrf, nil, http.StatusOK, &detail)
	return detail
}
