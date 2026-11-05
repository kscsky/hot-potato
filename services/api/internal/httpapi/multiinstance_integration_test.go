package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"testing"
	"time"

	"hotpotato/api/internal/ratelimit"
	"hotpotato/api/internal/realtime"
	"hotpotato/api/internal/service"
	"hotpotato/api/internal/store"
)

func TestPostgresPublisherCrossesInstances(t *testing.T) {
	env := newTestEnv(t)
	owner := env.client()
	me := owner.register("multi-owner@example.com")
	workspace := owner.createWorkspace("Multi Lab", "multi-lab")
	member := env.client()
	memberMe := member.register("multi-member@example.com")
	addMember(t, env, workspace.ID, memberMe.User.ID, "member")
	issue := owner.createIssue(workspace.ID, createIssueRequest{
		Title: "跨实例事件",
		Turns: []createTurnRequest{{HolderKind: "member", HolderID: me.User.ID, Title: "执行"}},
	}, nil)

	hubB := realtime.NewHub()
	publisherB := realtime.NewPublisher(
		env.store, hubB, slog.New(slog.NewTextHandler(io.Discard, nil)),
	)
	publisherB.Backend = "postgres"
	publisherB.Interval = 50 * time.Millisecond
	publisherCtx, cancelPublisher := context.WithCancel(context.Background())
	defer cancelPublisher()
	go publisherB.Run(publisherCtx)
	time.Sleep(150 * time.Millisecond)

	issueEvents, unsubscribeIssue := hubB.Subscribe("issue:" + issue.Issue.ID)
	defer unsubscribeIssue()
	userEvents, unsubscribeUser := hubB.Subscribe("user:" + me.User.ID)
	defer unsubscribeUser()

	member.do("POST", "/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+"/comments",
		map[string]any{"body": "来自另一个实例的评论"}, member.csrf, nil, http.StatusCreated, nil)

	deadline := time.After(3 * time.Second)
	seenComment := false
	seenNotification := false
	for !seenComment || !seenNotification {
		select {
		case event := <-issueEvents:
			if event.Type == "comment.created" {
				seenComment = true
			}
		case event := <-userEvents:
			if event.Type == "notification.created" || event.Type == "inbox.updated" {
				seenNotification = true
			}
		case <-deadline:
			t.Fatalf("events not fanned out: comment=%v notification=%v", seenComment, seenNotification)
		}
	}
}

func TestPostgresLimiterIsSharedAcrossInstances(t *testing.T) {
	env := newTestEnv(t)
	prefix := "test-" + time.Now().Format("150405.000000000")
	a := ratelimit.NewPostgres(env.store.Pool, prefix, 2, time.Minute)
	b := ratelimit.NewPostgres(env.store.Pool, prefix, 2, time.Minute)
	ctx := context.Background()

	if ok, err := a.Allow(ctx, "client"); err != nil || !ok {
		t.Fatalf("first allow = %v, %v", ok, err)
	}
	if ok, err := b.Allow(ctx, "client"); err != nil || !ok {
		t.Fatalf("second allow = %v, %v", ok, err)
	}
	if ok, err := a.Allow(ctx, "client"); err != nil || ok {
		t.Fatalf("third allow = %v, %v", ok, err)
	}
}

func TestTwoInstancesProduceOneHandoff(t *testing.T) {
	env := newTestEnv(t)
	owner := env.client()
	owner.register("multi-handoff@example.com")
	workspace := owner.createWorkspace("Handoff Multi", "handoff-multi")
	runtime := owner.createRuntime(workspace.ID, "双实例机器")
	agent := owner.createBoundAgent(workspace.ID, "双实例智能体", runtime.Runtime.ID)
	owner.createIssue(workspace.ID, createIssueRequest{
		Title: "双实例交接",
		Turns: []createTurnRequest{{HolderKind: "agent", HolderID: agent.ID, Title: "执行"}},
	}, nil)
	owner.heartbeatRuntime(runtime.Token, "test")
	claim := owner.claimRun(runtime.Token)
	runtimeDomain, err := env.store.RuntimeByID(
		context.Background(), env.store.Pool, workspace.ID, runtime.Runtime.ID,
	)
	if err != nil {
		t.Fatal(err)
	}
	input := service.CompleteInput{
		Delivered: "完成", Summary: "双实例只写一次交接。", NextBrief: "",
	}
	var waitGroup sync.WaitGroup
	for i := 0; i < 2; i++ {
		execution := service.NewExecution(env.store)
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			_ = execution.Complete(context.Background(), runtimeDomain,
				claim.RunID, claim.LeaseID, input)
		}()
	}
	waitGroup.Wait()

	var handoffs int
	if err := env.store.Pool.QueryRow(context.Background(), `
		SELECT count(*)::int FROM handoffs WHERE turn_id = $1::uuid
	`, claim.Turn.ID).Scan(&handoffs); err != nil {
		t.Fatal(err)
	}
	if handoffs != 1 {
		t.Fatalf("handoffs = %d, want 1", handoffs)
	}
}

func TestMaintenanceUsesSingleWriterLock(t *testing.T) {
	env := newTestEnv(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	release, acquired, err := env.store.TryAdvisoryLock(
		context.Background(), store.MaintenanceLockKey,
	)
	if err != nil || !acquired {
		t.Fatalf("acquire lock = %v, %v", acquired, err)
	}
	if env.execution.RunMaintenanceOnce(context.Background(), logger) {
		t.Fatal("maintenance ran while another instance held the lock")
	}
	release()
	if !env.execution.RunMaintenanceOnce(context.Background(), logger) {
		t.Fatal("maintenance did not run after the lock was released")
	}
}
