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
	Client     *client.Client
	Adapter    adapter.Adapter
	Config     config.Config
	Logger     *slog.Logger
	Redactor   *redact.Redactor
	authFailed atomic.Bool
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
	loopCtx, cancelLoop := context.WithCancel(ctx)
	defer cancelLoop()

	var waitGroup sync.WaitGroup
	waitGroup.Add(1)
	go func() {
		defer waitGroup.Done()
		l.heartbeatLoop(loopCtx)
	}()

	for loopCtx.Err() == nil && !l.authFailed.Load() {
		claim, err := l.Client.Claim(loopCtx, 25*time.Second)
		if err != nil {
			if loopCtx.Err() != nil {
				break
			}
			if isAuthError(err) {
				l.authFailed.Store(true)
				l.Logger.Error("运行时凭据无效或已轮换，daemon 停止轮询；请更新本地 token 后重启")
				break
			}
			l.Logger.Error("领取任务失败", "error", err)
			sleep(loopCtx, 2*time.Second)
			continue
		}
		if claim == nil {
			continue
		}
		l.execute(loopCtx, claim)
	}
	cancelLoop()
	waitGroup.Wait()
}

func (l *Loop) heartbeatLoop(ctx context.Context) {
	send := func() {
		beatCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		response, err := l.Client.Heartbeat(beatCtx, Version)
		if err != nil {
			if isAuthError(err) {
				l.authFailed.Store(true)
				l.Logger.Error("运行时凭据无效或已轮换，daemon 停止心跳；请更新本地 token 后重启")
				return
			}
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
	if l.authFailed.Load() {
		return
	}
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			send()
			if l.authFailed.Load() {
				return
			}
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
		KnowledgeNote:     claim.KnowledgeNote,
		SkillsNote:        claim.SkillsNote,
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
		l.reportFail(context.Background(), claim, "workdir_error", "无法创建运行目录。", "failed")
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
					if isAuthError(err) {
						l.authFailed.Store(true)
						l.Logger.Error("运行时凭据无效或已轮换，停止本次执行", "run_id", claim.RunID)
						cancelRun()
						return
					}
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
	if err := workdir.RemoveSkills(dir); err != nil {
		l.Logger.Warn("清理技能文件失败", "run_id", claim.RunID, "error", err)
	}

	finishCtx, cancelFinish := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancelFinish()

	// A cancel can arrive after the last periodic heartbeat. Check once more
	// before accepting the result so an in-flight run cannot complete anyway.
	if runErr == nil && !cancelled.Load() && parent.Err() == nil {
		beatCtx, cancelBeat := context.WithTimeout(context.Background(), 5*time.Second)
		response, beatErr := l.Client.RunHeartbeat(beatCtx, claim.RunID, claim.LeaseID)
		cancelBeat()
		if beatErr == nil && response.CancelRequested {
			cancelled.Store(true)
		}
	}

	switch {
	case cancelled.Load():
		l.Logger.Info("运行被用户取消", "run_id", claim.RunID)
		l.reportFail(finishCtx, claim, "cancelled", "用户取消了这次运行。", "cancelled")
	case runErr != nil:
		code, message, outcome := l.classifyRunError(runErr)
		if parent.Err() != nil {
			code = "daemon_shutdown"
			message = "daemon 正在退出。"
			outcome = "failed"
		} else {
			l.Logger.Warn("运行失败", "run_id", claim.RunID, "code", code, "error", message)
		}
		l.reportFail(finishCtx, claim, code, message, outcome)
	default:
		result.Delivered = l.Redactor.Redact(result.Delivered)
		result.Summary = l.Redactor.Redact(result.Summary)
		result.NextBrief = l.Redactor.Redact(result.NextBrief)
		for index := range result.OpenQuestions {
			result.OpenQuestions[index] = l.Redactor.Redact(result.OpenQuestions[index])
		}
		if err := l.completeWithRetry(finishCtx, claim, result); err != nil {
			var apiErr *client.APIError
			if errors.As(err, &apiErr) {
				switch apiErr.Code {
				case "validation_failed":
					l.Logger.Warn("交接内容不完整，已上报失败", "run_id", claim.RunID)
					l.reportFail(finishCtx, claim, "invalid_output", apiErr.Message, "failed")
					return
				case "cancel_requested":
					l.Logger.Info("完成前发现取消请求", "run_id", claim.RunID)
					l.reportFail(finishCtx, claim, "cancelled", "用户取消了这次运行。", "cancelled")
					return
				}
			}
			l.Logger.Error("提交运行结果失败", "run_id", claim.RunID, "error", err)
			return
		}
		l.Logger.Info("运行完成，已提交审核", "run_id", claim.RunID)
	}
}

func (l *Loop) classifyRunError(err error) (code, message, outcome string) {
	message = l.Redactor.Redact(err.Error())
	var exit *adapter.ExitError
	switch {
	case errors.Is(err, adapter.ErrExecutableNotFound):
		return "cli_not_found", message, "failed"
	case errors.Is(err, adapter.ErrStart):
		return "cli_start_failed", message, "failed"
	case errors.Is(err, adapter.ErrInvalidHandoff):
		return "invalid_handoff", message, "failed"
	case errors.Is(err, adapter.ErrTimeout):
		return "timeout", message, "cancelled"
	case errors.Is(err, adapter.ErrCancelled):
		return "cancelled", message, "cancelled"
	case errors.As(err, &exit):
		return "cli_exit", message, "failed"
	default:
		return "adapter_error", message, "failed"
	}
}

func (l *Loop) reportFail(ctx context.Context, claim *client.Claim, code, message, outcome string) {
	var lastErr error
	for attempt := 0; attempt < 5; attempt++ {
		if err := l.Client.Fail(ctx, claim.RunID, claim.LeaseID, code, message, outcome); err == nil {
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
			Citations: result.Citations,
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
	mu       sync.Mutex
	closed   bool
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
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return
	}
	select {
	case b.events <- event:
	default:
		// Drop under extreme backpressure; the next batch still proves liveness.
	}
}

func (b *eventBatcher) close() {
	b.mu.Lock()
	if !b.closed {
		b.closed = true
		close(b.events)
	}
	b.mu.Unlock()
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

func isAuthError(err error) bool {
	var apiErr *client.APIError
	return errors.As(err, &apiErr) && apiErr.Status == 401
}

func sleep(ctx context.Context, duration time.Duration) {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}
