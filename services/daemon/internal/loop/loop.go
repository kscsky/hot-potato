package loop

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"hotpotato/daemon/internal/adapter"
	"hotpotato/daemon/internal/client"
	"hotpotato/daemon/internal/config"
	"hotpotato/daemon/internal/redact"
	"hotpotato/daemon/internal/workdir"
)

var Version = "dev"

type Loop struct {
	Client   *client.Client
	Adapter  adapter.Adapter
	Config   config.Config
	Logger   *slog.Logger
	Redactor *redact.Redactor
}

func New(
	api *client.Client,
	agent adapter.Adapter,
	cfg config.Config,
	logger *slog.Logger,
	redactor *redact.Redactor,
) *Loop {
	return &Loop{Client: api, Adapter: agent, Config: cfg, Logger: logger, Redactor: redactor}
}

func (l *Loop) Run(ctx context.Context) {
	var waitGroup sync.WaitGroup
	waitGroup.Add(1)
	go func() {
		defer waitGroup.Done()
		l.heartbeatLoop(ctx)
	}()

	for ctx.Err() == nil {
		claim, err := l.Client.Claim(ctx, 25*time.Second)
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			l.Logger.Error("领取任务失败", "error", err)
			sleep(ctx, 2*time.Second)
			continue
		}
		if claim == nil {
			continue
		}
		l.execute(ctx, claim)
	}
	waitGroup.Wait()
}

func (l *Loop) heartbeatLoop(ctx context.Context) {
	send := func() {
		beatCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		response, err := l.Client.Heartbeat(beatCtx, Version)
		if err != nil {
			if ctx.Err() == nil {
				l.Logger.Warn("运行时心跳失败", "error", err)
			}
			return
		}
		if response.Reactivated > 0 {
			l.Logger.Info("运行时上线，已恢复等待中的回合", "count", response.Reactivated)
		}
	}
	send()
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			send()
		}
	}
}

func (l *Loop) execute(parent context.Context, claim *client.Claim) {
	invocation := adapter.Invocation{
		RunID:             claim.RunID,
		IssueTitle:        claim.Issue.Title,
		IssueDescription:  claim.Issue.Description,
		TurnTitle:         claim.Turn.Title,
		TurnBrief:         claim.Turn.Brief,
		TurnPosition:      claim.Turn.Position,
		AgentName:         claim.Agent.Name,
		AgentInstructions: claim.Agent.Instructions,
		HasNext:           claim.HasNext,
	}
	if claim.PreviousHandoff != nil {
		invocation.PreviousSummary = claim.PreviousHandoff.Summary
		invocation.PreviousNextBrief = claim.PreviousHandoff.NextBrief
		invocation.PreviousQuestions = claim.PreviousHandoff.OpenQuestions
	}
	dir, err := workdir.Prepare(l.Config.WorkRoot, invocation)
	if err != nil {
		l.Logger.Error("创建运行目录失败", "run_id", claim.RunID, "error", err)
		l.reportFail(context.Background(), claim, "workdir_error", "无法创建运行目录。")
		return
	}
	invocation.WorkDir = dir

	l.Logger.Info("开始执行运行",
		"run_id", claim.RunID, "issue", claim.Issue.Title,
		"turn", claim.Turn.Title, "agent", claim.Agent.Name,
	)

	runCtx, cancelRun := context.WithTimeout(parent, l.Config.RunTimeout)
	defer cancelRun()
	var cancelled atomic.Bool

	events := newEventBatcher(l.Client, claim, l.Redactor, l.Logger)
	var heartbeatWG sync.WaitGroup
	heartbeatCtx, stopHeartbeat := context.WithCancel(parent)
	heartbeatWG.Add(1)
	go func() {
		defer heartbeatWG.Done()
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-heartbeatCtx.Done():
				return
			case <-ticker.C:
				beatCtx, cancel := context.WithTimeout(heartbeatCtx, 10*time.Second)
				response, err := l.Client.RunHeartbeat(beatCtx, claim.RunID, claim.LeaseID)
				cancel()
				if err != nil {
					var apiErr *client.APIError
					if errors.As(err, &apiErr) &&
						(apiErr.Code == "stale_lease" || apiErr.Code == "lease_expired") {
						l.Logger.Warn("租约已失效，停止本次执行", "run_id", claim.RunID)
						cancelRun()
						return
					}
					continue
				}
				if response.CancelRequested {
					cancelled.Store(true)
					cancelRun()
					return
				}
			}
		}
	}()

	result, runErr := l.Adapter.Run(runCtx, invocation, func(event adapter.Event) error {
		events.add(client.Event{
			Kind: event.Kind, Content: l.Redactor.Redact(event.Content),
		})
		return nil
	})

	stopHeartbeat()
	heartbeatWG.Wait()
	events.close()

	finishCtx, cancelFinish := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancelFinish()

	switch {
	case cancelled.Load():
		l.Logger.Info("运行被用户取消", "run_id", claim.RunID)
		l.reportFail(finishCtx, claim, "cancelled", "用户取消了这次运行。")
	case runErr != nil:
		message := l.Redactor.Redact(runErr.Error())
		if parent.Err() != nil {
			l.reportFail(finishCtx, claim, "daemon_shutdown", "daemon 正在退出。")
		} else {
			l.Logger.Warn("运行失败", "run_id", claim.RunID, "error", message)
			l.reportFail(finishCtx, claim, "adapter_error", message)
		}
	default:
		result.Delivered = l.Redactor.Redact(result.Delivered)
		result.Summary = l.Redactor.Redact(result.Summary)
		result.NextBrief = l.Redactor.Redact(result.NextBrief)
		for index := range result.OpenQuestions {
			result.OpenQuestions[index] = l.Redactor.Redact(result.OpenQuestions[index])
		}
		if err := l.completeWithRetry(finishCtx, claim, result); err != nil {
			var apiErr *client.APIError
			if errors.As(err, &apiErr) && apiErr.Code == "validation_failed" {
				l.Logger.Warn("交接内容不完整，已上报失败", "run_id", claim.RunID)
				l.reportFail(finishCtx, claim, "invalid_output", apiErr.Message)
				return
			}
			l.Logger.Error("提交运行结果失败", "run_id", claim.RunID, "error", err)
			return
		}
		l.Logger.Info("运行完成，已提交审核", "run_id", claim.RunID)
	}
}

func (l *Loop) reportFail(ctx context.Context, claim *client.Claim, code, message string) {
	var lastErr error
	for attempt := 0; attempt < 5; attempt++ {
		if err := l.Client.Fail(ctx, claim.RunID, claim.LeaseID, code, message); err == nil {
			return
		} else {
			lastErr = err
			var apiErr *client.APIError
			if errors.As(err, &apiErr) {
				return
			}
		}
		sleep(ctx, 500*time.Millisecond)
	}
	if lastErr != nil {
		l.Logger.Error("上报失败结果失败", "run_id", claim.RunID, "error", lastErr)
	}
}

func (l *Loop) completeWithRetry(ctx context.Context, claim *client.Claim, result adapter.Result) error {
	var lastErr error
	for attempt := 0; attempt < 5; attempt++ {
		err := l.Client.Complete(ctx, claim.RunID, claim.LeaseID, client.Result{
			Delivered: result.Delivered, Summary: result.Summary,
			NextBrief: result.NextBrief, OpenQuestions: result.OpenQuestions,
		})
		if err == nil {
			return nil
		}
		lastErr = err
		var apiErr *client.APIError
		if errors.As(err, &apiErr) {
			return err
		}
		sleep(ctx, 500*time.Millisecond)
	}
	return lastErr
}

type eventBatcher struct {
	client   *client.Client
	claim    *client.Claim
	redactor *redact.Redactor
	logger   *slog.Logger
	events   chan client.Event
	done     chan struct{}
}

func newEventBatcher(
	api *client.Client,
	claim *client.Claim,
	redactor *redact.Redactor,
	logger *slog.Logger,
) *eventBatcher {
	batcher := &eventBatcher{
		client: api, claim: claim, redactor: redactor, logger: logger,
		events: make(chan client.Event, 512),
		done:   make(chan struct{}),
	}
	go batcher.run()
	return batcher
}

func (b *eventBatcher) add(event client.Event) {
	select {
	case b.events <- event:
	default:
		// Drop under extreme backpressure; the next batch still proves liveness.
	}
}

func (b *eventBatcher) close() {
	close(b.events)
	<-b.done
}

func (b *eventBatcher) run() {
	defer close(b.done)
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	seq := 0
	batch := make([]client.Event, 0, 20)

	flush := func() {
		if len(batch) == 0 {
			return
		}
		for attempt := 0; attempt < 3; attempt++ {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			_, err := b.client.Events(ctx, b.claim.RunID, b.claim.LeaseID, batch)
			cancel()
			if err == nil {
				batch = batch[:0]
				return
			}
			var apiErr *client.APIError
			if errors.As(err, &apiErr) {
				b.logger.Warn("日志上传被拒绝", "run_id", b.claim.RunID, "code", apiErr.Code)
				batch = batch[:0]
				return
			}
			time.Sleep(300 * time.Millisecond)
		}
		b.logger.Warn("日志上传失败，已丢弃这一批", "run_id", b.claim.RunID)
		batch = batch[:0]
	}

	for {
		select {
		case event, ok := <-b.events:
			if !ok {
				flush()
				return
			}
			seq++
			event.Seq = seq
			if event.Kind == "" {
				event.Kind = "stdout"
			}
			batch = append(batch, event)
			if len(batch) >= 20 {
				flush()
			}
		case <-ticker.C:
			flush()
		}
	}
}

func sleep(ctx context.Context, duration time.Duration) {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}
