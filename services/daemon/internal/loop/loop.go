package loop

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"hotpotato/daemon/internal/adapter"
	"hotpotato/daemon/internal/client"
	"hotpotato/daemon/internal/config"
	"hotpotato/daemon/internal/mcpprobe"
	"hotpotato/daemon/internal/mcpproxy"
	"hotpotato/daemon/internal/redact"
	"hotpotato/daemon/internal/repository"
	"hotpotato/daemon/internal/sandbox"
	"hotpotato/daemon/internal/workdir"
)

var Version = "dev"

type Loop struct {
	Client     *client.Client
	Adapter    adapter.Adapter
	Adapters   map[string]adapter.Adapter
	Config     config.Config
	Logger     *slog.Logger
	Redactor   *redact.Redactor
	Repos      *repository.Manager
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
		if claim.Mode == "invocation" {
			l.executeInvocation(loopCtx, claim)
			continue
		}
		if claim.Mode == "mcp_probe" {
			l.executeMCPProbe(loopCtx, claim)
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

// runTimeout applies the per-agent override when the workspace set one;
// the daemon-wide default stays the fallback.
func (l *Loop) runTimeout(agentOverrideMinutes int) time.Duration {
	if agentOverrideMinutes > 0 {
		return time.Duration(agentOverrideMinutes) * time.Minute
	}
	return l.Config.RunTimeout
}

// previousRunDir 解析上一棒运行目录，用于把其文档类交付物全文注入本棒
// 提示词。上一棒可能在另一台机器或另一个 work-root 上跑，目录不存在时
// 返回空串（降级为只注入清单）。runID 来自服务端，仍做一次字符白名单校验。
func (l *Loop) previousRunDir(runID string) string {
	for _, r := range runID {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
			return ""
		}
	}
	if runID == "" {
		return ""
	}
	dir := filepath.Join(l.Config.WorkRoot, runID)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return ""
	}
	return dir
}

func (l *Loop) selectAdapter(id string) (adapter.Adapter, bool) {
	if id == "" {
		id = "claude"
	}
	if l.Adapters != nil {
		if agent, ok := l.Adapters[id]; ok {
			return agent, true
		}
	}
	if l.Adapter != nil && (l.Adapters == nil || l.Adapter.Name() == id) {
		return l.Adapter, true
	}
	return nil, false
}

func (l *Loop) executeInvocation(parent context.Context, claim *client.Claim) {
	if claim.InvocationID == nil || *claim.InvocationID == "" {
		l.Logger.Warn("invocation claim 缺少 id")
		return
	}
	invocationID := *claim.InvocationID
	agent, ok := l.selectAdapter(claim.Agent.AdapterID)
	if !ok {
		l.Logger.Warn("本地没有配置该适配器", "invocation_id", invocationID,
			"adapter", claim.Agent.AdapterID)
		l.reportInvocationFail(context.Background(), claim, "adapter_not_configured",
			"daemon 本地没有配置这个智能体需要的适配器。", "failed", nil)
		return
	}
	invocation := adapter.Invocation{
		Mode:              "invocation",
		RunID:             invocationID,
		WorkspaceID:       claim.WorkspaceID,
		LeaseID:           claim.LeaseID,
		IssueTitle:        claim.Issue.Title,
		IssueDescription:  claim.Issue.Description,
		TurnTitle:         "直接调用",
		TurnBrief:         claim.Prompt,
		TurnPosition:      1,
		AgentName:         claim.Agent.Name,
		AgentInstructions: claim.Agent.Instructions,
		AgentModel:        claim.Agent.Model,
		KnowledgeNote:     claim.KnowledgeNote,
		SkillsNote:        claim.SkillsNote,
	}
	if claim.Intent == "clarify" {
		invocation.Mode = "clarify"
		invocation.ClarifyContext = string(claim.Clarification)
		if claim.Turn.ID != "" {
			invocation.TurnTitle = claim.Turn.Title
			invocation.TurnBrief = claim.Turn.Brief
			invocation.TurnPosition = claim.Turn.Position
		}
		if claim.PreviousHandoff != nil {
			invocation.PreviousSummary = claim.PreviousHandoff.Summary
			invocation.PreviousNextBrief = claim.PreviousHandoff.NextBrief
			invocation.PreviousQuestions = claim.PreviousHandoff.OpenQuestions
			invocation.PreviousContract = claim.PreviousHandoff.Contract
			invocation.PreviousRunDir = l.previousRunDir(claim.PreviousHandoff.RunID)
		}
	}
	if claim.TriggerComment != nil {
		invocation.TriggerComment = &adapter.CommentTrigger{
			Author: claim.TriggerComment.Author, Body: claim.TriggerComment.Body,
			CreatedAt: claim.TriggerComment.CreatedAt,
		}
	}
	invocation.MCPServers = claimMCPServers(claim)
	dir, err := workdir.Prepare(l.Config.WorkRoot, invocation)
	if err != nil {
		l.Logger.Error("创建调用目录失败", "invocation_id", invocationID, "error", err)
		l.reportInvocationFail(context.Background(), claim, "workdir_error",
			"无法创建运行目录。", "failed", nil)
		return
	}
	invocation.WorkDir = dir

	events := newInvocationEventBatcher(l.Client, invocationID, claim.LeaseID, l.Redactor, l.Logger)
	startDetail := claim.Agent.AdapterID
	if claim.Intent == "clarify" {
		switch claim.Agent.AdapterID {
		case "claude", "codex":
			startDetail += " · 需求预检（文件工具只读，MCP 按放行清单）"
		default:
			startDetail += " · 需求预检（MCP 按放行清单）"
		}
	}
	events.add(structuredClientEvent("lifecycle", "启动 Agent CLI", startDetail, nil))
	if note := mcpSupportNote(claim.Agent.AdapterID, invocation.MCPServers); note != "" {
		events.add(structuredClientEvent("status", "MCP 配置未注入", note, nil))
	}
	if note := mcpClarifySkipNote(invocation); note != "" {
		events.add(structuredClientEvent("status", "MCP 服务器已跳过", note, nil))
	}

	timeout := l.runTimeout(claim.Agent.TurnTimeoutMinutes)
	if claim.Intent == "clarify" && l.Config.ClarifyTimeout > 0 {
		timeout = l.Config.ClarifyTimeout
	}
	runCtx, cancelRun := context.WithTimeout(parent, timeout)
	defer cancelRun()
	var cancelled atomic.Bool
	heartbeatCtx, stopHeartbeat := context.WithCancel(parent)
	var heartbeatWG sync.WaitGroup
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
				response, err := l.Client.InvocationHeartbeat(beatCtx, invocationID, claim.LeaseID)
				cancel()
				if err != nil {
					var apiErr *client.APIError
					if errors.As(err, &apiErr) &&
						(apiErr.Code == "stale_lease" || apiErr.Code == "lease_expired") {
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

	startedAt := time.Now()
	result, runErr := l.runWithInfraRetry(runCtx, &cancelled, agent, invocation, func(event adapter.Event) error {
		if event.Kind == "stdout" {
			l.Logger.Debug("调用输出", "invocation_id", invocationID,
				"content", truncateRunes(event.Content, 500))
		} else {
			l.Logger.Info("调用事件", "invocation_id", invocationID,
				"kind", event.Kind, "content", truncateRunes(event.Content, 500))
		}
		events.add(client.Event{
			Kind: event.Kind, Content: l.Redactor.Redact(event.Content),
			Payload: redactPayload(l.Redactor, event.Payload),
		})
		return nil
	})
	stopHeartbeat()
	heartbeatWG.Wait()

	elapsed := time.Since(startedAt)
	switch {
	case cancelled.Load():
		events.add(structuredClientEvent(
			"error", "调用已取消", "用户取消了这次调用。",
			map[string]any{"duration_ms": elapsed.Milliseconds()},
		))
	case runErr != nil:
		code, message, _ := l.classifyRunError(runErr)
		class, subtype := adapter.ClassifyFailure(runErr)
		events.add(structuredClientEvent(
			"error", "调用失败", code+": "+truncateRunes(message, 300),
			map[string]any{
				"duration_ms":   elapsed.Milliseconds(),
				"failure_class": class, "failure_subtype": subtype,
			},
		))
	default:
		events.add(structuredClientEvent(
			"done", "调用完成", truncateRunes(result.Summary, 300),
			map[string]any{
				"duration_ms":       elapsed.Milliseconds(),
				"input_tokens":      result.Usage.InputTokens,
				"output_tokens":     result.Usage.OutputTokens,
				"cache_read_tokens": result.Usage.CacheReadTokens,
				"cost_usd":          result.Usage.CostUSD,
				"tool_calls":        result.Usage.ToolCalls,
			},
		))
	}
	appendMCPAuditEvent(events.add, dir)
	events.close()
	if err := workdir.RemoveSkills(dir); err != nil {
		l.Logger.Warn("清理技能文件失败", "invocation_id", invocationID, "error", err)
	}

	finishCtx, cancelFinish := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelFinish()
	switch {
	case cancelled.Load():
		l.reportInvocationFail(finishCtx, claim, "cancelled", "用户取消了这次调用。", "cancelled", nil)
	case runErr != nil:
		code, message, outcome := l.classifyRunError(runErr)
		var failure *client.FailureInfo
		if parent.Err() != nil {
			code = "daemon_shutdown"
			message = "daemon 正在退出。"
			outcome = "failed"
		} else {
			failure = buildFailureInfo(runErr)
		}
		l.reportInvocationFail(finishCtx, claim, code, message, outcome, failure)
	default:
		result.Delivered = l.Redactor.Redact(result.Delivered)
		result.Summary = l.Redactor.Redact(result.Summary)
		questions := make([]string, 0, len(result.OpenQuestions))
		for _, question := range result.OpenQuestions {
			questions = append(questions, l.Redactor.Redact(question))
		}
		err := l.Client.CompleteInvocation(finishCtx, invocationID, claim.LeaseID,
			client.InvocationResult{
				Delivered: result.Delivered, Summary: result.Summary,
				NextBrief:       l.Redactor.Redact(result.NextBrief),
				OpenQuestions:   questions,
				Citations:       result.Citations,
				Clarify:         result.Clarify,
				InputTokens:     result.Usage.InputTokens,
				OutputTokens:    result.Usage.OutputTokens,
				CacheReadTokens: result.Usage.CacheReadTokens,
				CostUSD:         result.Usage.CostUSD,
				ToolCalls:       result.Usage.ToolCalls,
			})
		if err != nil {
			l.Logger.Error("提交调用结果失败", "invocation_id", invocationID, "error", err)
		}
	}
}

func claimMCPServers(claim *client.Claim) []adapter.MCPServer {
	if len(claim.MCPServers) == 0 {
		return nil
	}
	servers := make([]adapter.MCPServer, 0, len(claim.MCPServers))
	for _, server := range claim.MCPServers {
		servers = append(servers, adapter.MCPServer{
			Name: server.Name, Transport: server.Transport,
			Command: server.Command, URL: server.URL,
			Env: server.Env, Headers: server.Headers,
			AllowedTools: server.AllowedTools,
		})
	}
	return servers
}

// mcpSupportNote warns once per run when the selected adapter cannot receive
// MCP configuration.
func mcpSupportNote(adapterID string, servers []adapter.MCPServer) string {
	if len(servers) == 0 || adapter.SupportsMCPInjection(adapterID) {
		return ""
	}
	names := make([]string, 0, len(servers))
	for _, server := range servers {
		names = append(names, server.Name)
	}
	return "适配器 " + adapterID + " 暂不支持注入 MCP 配置，已跳过: " + strings.Join(names, ", ")
}

// mcpClarifySkipNote lists remote (sse) servers dropped in clarify mode: the
// precheck tool allowlist can only be enforced on stdio servers.
func mcpClarifySkipNote(inv adapter.Invocation) string {
	if inv.Mode != "clarify" {
		return ""
	}
	names := []string{}
	for _, server := range inv.MCPServers {
		if server.Transport == "sse" {
			names = append(names, server.Name)
		}
	}
	if len(names) == 0 {
		return ""
	}
	return "预检的工具放行只支持本地（stdio）服务器，已跳过远程服务器: " + strings.Join(names, ", ")
}

// appendMCPAuditEvent summarizes the mcp-proxy audit file (precheck tool
// calls, allowed and intercepted) into one run-log event.
func appendMCPAuditEvent(add func(client.Event), dir string) {
	if dir == "" {
		return
	}
	file, err := os.Open(filepath.Join(dir, mcpproxy.AuditFileName))
	if err != nil {
		return
	}
	defer file.Close()
	allowedCounts := map[string]int{}
	deniedCounts := map[string]int{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		var record struct {
			Tool    string `json:"tool"`
			Allowed bool   `json:"allowed"`
		}
		if json.Unmarshal(scanner.Bytes(), &record) != nil || record.Tool == "" {
			continue
		}
		if record.Allowed {
			allowedCounts[record.Tool]++
		} else {
			deniedCounts[record.Tool]++
		}
	}
	if len(allowedCounts)+len(deniedCounts) == 0 {
		return
	}
	parts := []string{}
	for _, name := range sortedCountKeys(allowedCounts) {
		parts = append(parts, fmt.Sprintf("放行 %s ×%d", name, allowedCounts[name]))
	}
	for _, name := range sortedCountKeys(deniedCounts) {
		parts = append(parts, fmt.Sprintf("拦截 %s ×%d", name, deniedCounts[name]))
	}
	add(structuredClientEvent("status", "MCP 预检工具调用", strings.Join(parts, "；"), nil))
}

func sortedCountKeys(counts map[string]int) []string {
	keys := make([]string, 0, len(counts))
	for key := range counts {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func (l *Loop) executeMCPProbe(parent context.Context, claim *client.Claim) {
	if claim.MCPProbe == nil {
		l.Logger.Warn("MCP 探测 claim 缺少任务内容")
		return
	}
	probe := claim.MCPProbe
	l.Logger.Info("开始探测 MCP 服务器", "job_id", probe.JobID, "transport", probe.Transport)
	tools, err := mcpprobe.Probe(parent, mcpprobe.Config{
		Transport: probe.Transport, Command: probe.Command,
		URL: probe.URL, Env: probe.Env, Headers: probe.Headers,
	})
	probeErr := ""
	if err != nil {
		probeErr = err.Error()
		l.Logger.Warn("MCP 服务器探测失败", "job_id", probe.JobID, "error", err)
	} else {
		l.Logger.Info("MCP 服务器探测成功", "job_id", probe.JobID, "tools", len(tools))
	}
	reportCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if reportErr := l.Client.ReportMCPProbeResult(
		reportCtx, probe.JobID, claim.LeaseID, tools, probeErr,
	); reportErr != nil {
		l.Logger.Error("提交 MCP 探测结果失败", "job_id", probe.JobID, "error", reportErr)
	}
}

// infraRetryBackoffs 基础设施故障的自动重试退避：30s → 120s，最多 2 次。
// 模型侧问题（解析失败、退出码、超时）不进入自动重试——重试解决不了犯蠢。
var infraRetryBackoffs = []time.Duration{30 * time.Second, 120 * time.Second}

// runWithInfraRetry 包装适配器执行：仅当失败被分类为基础设施故障（网关 5xx、
// 网络断开、环境问题）时自动指数退避重试；取消、超时、daemon 退出都不重试。
// 每次重试都发射 retry 事件，UI 据此渲染「尝试 1 ✕ → 退避 30s → 尝试 2」时间线。
func (l *Loop) runWithInfraRetry(
	ctx context.Context, cancelled *atomic.Bool,
	agent adapter.Adapter, invocation adapter.Invocation,
	emit func(adapter.Event) error,
) (adapter.Result, error) {
	result, err := agent.Run(ctx, invocation, emit)
	for attempt := 1; err != nil && attempt <= len(infraRetryBackoffs); attempt++ {
		if cancelled.Load() || ctx.Err() != nil {
			return result, err
		}
		if errors.Is(err, adapter.ErrCancelled) || errors.Is(err, adapter.ErrTimeout) {
			return result, err
		}
		class, subtype := adapter.ClassifyFailure(err)
		if !adapter.RetryableClass(class) {
			return result, err
		}
		backoff := infraRetryBackoffs[attempt-1]
		_ = emit(adapter.Event{
			Kind:    "retry",
			Content: fmt.Sprintf("%s（%s），%.0f 秒后自动重试（第 %d/%d 次）", subtype, truncateRunes(err.Error(), 200), backoff.Seconds(), attempt, len(infraRetryBackoffs)),
			Payload: map[string]any{
				"attempt": attempt, "max_attempts": len(infraRetryBackoffs),
				"backoff_seconds": int(backoff.Seconds()),
				"failure_class":   class, "failure_subtype": subtype,
			},
		})
		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return result, err
		case <-timer.C:
		}
		if cancelled.Load() {
			return result, err
		}
		_ = emit(adapter.Event{
			Kind:    "lifecycle",
			Content: fmt.Sprintf("自动重试 · 第 %d/%d 次开始", attempt, len(infraRetryBackoffs)),
			Payload: map[string]any{"attempt": attempt},
		})
		result, err = agent.Run(ctx, invocation, emit)
	}
	return result, err
}

func (l *Loop) reportInvocationFail(
	ctx context.Context, claim *client.Claim, code, message, outcome string,
	failure *client.FailureInfo,
) {
	if claim.InvocationID == nil {
		return
	}
	for attempt := 0; attempt < 5; attempt++ {
		err := l.Client.FailInvocation(
			ctx, *claim.InvocationID, claim.LeaseID, code, message, outcome, failure,
		)
		if err == nil {
			return
		}
		var apiErr *client.APIError
		if errors.As(err, &apiErr) {
			return
		}
		sleep(ctx, 500*time.Millisecond)
	}
}

func (l *Loop) execute(parent context.Context, claim *client.Claim) {
	agent, ok := l.selectAdapter(claim.Agent.AdapterID)
	if !ok {
		l.Logger.Warn("本地没有配置该适配器", "run_id", claim.RunID,
			"adapter", claim.Agent.AdapterID)
		l.reportFail(context.Background(), claim, "adapter_not_configured",
			"daemon 本地没有配置这个智能体需要的适配器。", "failed", nil, nil)
		return
	}
	invocation := adapter.Invocation{
		RunID:                claim.RunID,
		WorkspaceID:          claim.WorkspaceID,
		LeaseID:              claim.LeaseID,
		IssueTitle:           claim.Issue.Title,
		IssueDescription:     claim.Issue.Description,
		TurnTitle:            claim.Turn.Title,
		TurnBrief:            claim.Turn.Brief,
		TurnPosition:         claim.Turn.Position,
		AgentName:            claim.Agent.Name,
		AgentInstructions:    claim.Agent.Instructions,
		AgentModel:           claim.Agent.Model,
		KnowledgeNote:        claim.KnowledgeNote,
		SkillsNote:           claim.SkillsNote,
		ClarificationContext: string(claim.Clarification),
		HasNext:              claim.HasNext,
	}
	if claim.PreviousHandoff != nil {
		invocation.PreviousSummary = claim.PreviousHandoff.Summary
		invocation.PreviousNextBrief = claim.PreviousHandoff.NextBrief
		invocation.PreviousQuestions = claim.PreviousHandoff.OpenQuestions
		invocation.PreviousContract = claim.PreviousHandoff.Contract
		invocation.PreviousRunDir = l.previousRunDir(claim.PreviousHandoff.RunID)
	}
	if claim.Resume != nil {
		invocation.ResumeMode = claim.Resume.Mode
		invocation.ResumeFromRunID = claim.Resume.FromRunID
		invocation.RetryContext = claim.Resume.Context
	}
	invocation.MCPServers = claimMCPServers(claim)
	var repoWorkspace *repository.Workspace
	var dir string
	if claim.Repository != nil {
		if l.Repos == nil {
			l.reportFail(context.Background(), claim, "repository_unsupported",
				"daemon 未配置仓库能力。", "failed", nil, nil)
			return
		}
		workspace, repoErr := l.Repos.Prepare(
			context.WithoutCancel(parent),
			repository.Claim{
				ID: claim.Repository.ID, Name: claim.Repository.Name,
				Kind: claim.Repository.Kind, Mode: claim.Repository.Mode,
				BaseBranch: claim.Repository.BaseBranch,
				Branch:     claim.Repository.Branch, Baseline: claim.Repository.Baseline,
			},
			claim.RunID, claim.Issue.ID,
		)
		if repoErr != nil {
			code := repositoryFailureCode(repoErr)
			l.Logger.Warn("仓库准备失败", "run_id", claim.RunID, "code", code, "error", repoErr)
			l.reportFail(context.Background(), claim, code, repositoryFailureMessage(code), "failed", nil, nil)
			return
		}
		repoWorkspace = workspace
		dir = workspace.Path
		if workspace.Mode() == "worktree" {
			if err := workdir.WriteMetadata(dir, invocation); err != nil {
				workspace.Cleanup(context.WithoutCancel(parent))
				l.Logger.Error("写入运行上下文失败", "run_id", claim.RunID, "error", err)
				l.reportFail(context.Background(), claim, "workdir_error", "无法写入运行上下文。", "failed", nil, nil)
				return
			}
		}
	} else {
		var err error
		dir, err = workdir.Prepare(l.Config.WorkRoot, invocation)
		if err != nil {
			l.Logger.Error("创建运行目录失败", "run_id", claim.RunID, "error", err)
			l.reportFail(context.Background(), claim, "workdir_error", "无法创建运行目录。", "failed", nil, nil)
			return
		}
		if invocation.ResumeMode == "resume" && invocation.ResumeFromRunID != "" {
			if err := workdir.Resume(l.Config.WorkRoot, invocation.ResumeFromRunID, dir); err != nil {
				l.Logger.Warn("续跑目录复制失败，按全新目录继续",
					"run_id", claim.RunID, "from", invocation.ResumeFromRunID, "error", err)
			} else if err := workdir.WriteMetadata(dir, invocation); err != nil {
				l.Logger.Error("写入运行上下文失败", "run_id", claim.RunID, "error", err)
				l.reportFail(context.Background(), claim, "workdir_error", "无法写入运行上下文。", "failed", nil, nil)
				return
			}
		}
	}
	invocation.WorkDir = dir

	l.Logger.Info("开始执行运行",
		"run_id", claim.RunID, "issue", claim.Issue.Title,
		"turn", claim.Turn.Title, "agent", claim.Agent.Name,
	)

	runCtx, cancelRun := context.WithTimeout(parent, l.runTimeout(claim.Agent.TurnTimeoutMinutes))
	defer cancelRun()
	var cancelled atomic.Bool

	events := newEventBatcher(l.Client, claim, l.Redactor, l.Logger)
	watcher := newHeartbeatWatcher(dir, events, l.Redactor)
	addEvent := func(event client.Event) {
		watcher.markEvent()
		events.add(event)
	}
	sandboxKind, sandboxRef := "none", ""
	if l.Config.SandboxMode == sandbox.ModeContainer {
		if image := l.Config.SandboxImageFor(claim.Agent.AdapterID); image != "" {
			sandboxKind = sandbox.ModeContainer
			sandboxRef = image
		}
	}
	initialBeatCtx, cancelInitialBeat := context.WithTimeout(parent, 10*time.Second)
	if _, err := l.Client.RunHeartbeatWithSandbox(
		initialBeatCtx, claim.RunID, claim.LeaseID, sandboxKind, sandboxRef,
	); err != nil {
		l.Logger.Warn("首次运行时心跳失败", "run_id", claim.RunID, "error", err)
	}
	cancelInitialBeat()
	var heartbeatWG sync.WaitGroup
	heartbeatCtx, stopHeartbeat := context.WithCancel(parent)
	heartbeatWG.Add(1)
	go func() {
		defer heartbeatWG.Done()
		watcher.run(heartbeatCtx)
	}()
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
				response, err := l.Client.RunHeartbeatWithSandbox(
					beatCtx, claim.RunID, claim.LeaseID, sandboxKind, sandboxRef,
				)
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

	startedAt := time.Now()
	startDetail := claim.Agent.AdapterID
	if sandboxKind == "container" && sandboxRef != "" {
		startDetail += " · 容器 " + sandboxRef
	} else {
		startDetail += " · 宿主直接执行"
	}
	addEvent(structuredClientEvent(
		"lifecycle", "启动 Agent CLI", startDetail, nil,
	))
	if note := mcpSupportNote(claim.Agent.AdapterID, invocation.MCPServers); note != "" {
		addEvent(structuredClientEvent("status", "MCP 配置未注入", note, nil))
	}
	if note := mcpClarifySkipNote(invocation); note != "" {
		addEvent(structuredClientEvent("status", "MCP 服务器已跳过", note, nil))
	}
	if invocation.ResumeMode == "resume" && invocation.ResumeFromRunID != "" {
		addEvent(structuredClientEvent(
			"lifecycle", "续跑", "已沿用上一次运行的文件与上下文。", nil,
		))
	}

	result, runErr := l.runWithInfraRetry(runCtx, &cancelled, agent, invocation, func(event adapter.Event) error {
		addEvent(client.Event{
			Kind: event.Kind, Content: l.Redactor.Redact(event.Content),
			Payload: redactPayload(l.Redactor, event.Payload),
		})
		return nil
	})

	elapsed := time.Since(startedAt)
	switch {
	case cancelled.Load():
		addEvent(structuredClientEvent(
			"error", "run 已取消", "用户取消了这次运行。",
			map[string]any{"duration_ms": elapsed.Milliseconds()},
		))
	case runErr != nil:
		code, message, _ := l.classifyRunError(runErr)
		class, subtype := adapter.ClassifyFailure(runErr)
		addEvent(structuredClientEvent(
			"error", "run 失败", code+": "+truncateRunes(message, 300),
			map[string]any{
				"duration_ms":   elapsed.Milliseconds(),
				"failure_class": class, "failure_subtype": subtype,
			},
		))
	default:
		addEvent(structuredClientEvent(
			"done", "run 完成", truncateRunes(result.Summary, 300),
			map[string]any{
				"duration_ms":       elapsed.Milliseconds(),
				"input_tokens":      result.Usage.InputTokens,
				"output_tokens":     result.Usage.OutputTokens,
				"cache_read_tokens": result.Usage.CacheReadTokens,
				"cost_usd":          result.Usage.CostUSD,
				"tool_calls":        result.Usage.ToolCalls,
			},
		))
	}

	if runErr == nil && !cancelled.Load() && len(result.Artifacts)+len(result.ProcessFiles) > 0 {
		uploadCtx, cancelUpload := context.WithTimeout(context.Background(), 60*time.Second)
		// 交付物与过程文件都归档：过程文件不参与验收，但留档供人预览溯源。
		l.uploadDeliverables(uploadCtx, claim, dir,
			append(append([]adapter.ArtifactDraft{}, result.Artifacts...), result.ProcessFiles...),
			addEvent)
		cancelUpload()
	}

	stopHeartbeat()
	heartbeatWG.Wait()
	appendMCPAuditEvent(events.add, dir)
	events.close()
	if err := workdir.RemoveSkills(dir); err != nil {
		l.Logger.Warn("清理技能文件失败", "run_id", claim.RunID, "error", err)
	}
	if l.Config.SandboxMode == sandbox.ModeContainer {
		launcher := sandbox.New(l.Config.SandboxSettings())
		if err := launcher.Cleanup(context.WithoutCancel(parent), claim.RunID); err != nil {
			l.Logger.Warn("清理沙箱容器失败", "run_id", claim.RunID, "error", err)
		}
	}

	finishCtx, cancelFinish := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelFinish()

	var repoMetadata *repository.Metadata
	var repoClientMetadata *client.RepositoryMetadata
	if repoWorkspace != nil {
		metadata, finalizeErr := repoWorkspace.Finalize(context.WithoutCancel(parent), claim.RunID)
		if finalizeErr != nil {
			if repoWorkspace.Mode() == "worktree" {
				l.Logger.Error("仓库收尾失败，worktree 已保留",
					"run_id", claim.RunID, "path", repoWorkspace.Path, "error", finalizeErr)
			} else {
				repoWorkspace.Cleanup(context.WithoutCancel(parent))
				l.Logger.Error("仓库收尾失败", "run_id", claim.RunID, "error", finalizeErr)
			}
			l.reportFail(finishCtx, claim, "repository_commit_failed", finalizeErr.Error(), "failed", nil, nil)
			return
		}
		repoMetadata = &metadata
		repoClientMetadata = &client.RepositoryMetadata{
			Branch: metadata.Branch, Baseline: metadata.Baseline, Head: metadata.Head,
		}
		if len(metadata.Diff) > 0 {
			if err := l.Client.UploadArtifact(
				finishCtx, claim.RunID, claim.LeaseID, "diff", "issue.diff",
				"text/x-diff", metadata.Diff,
			); err != nil {
				repoWorkspace.Cleanup(context.WithoutCancel(parent))
				l.Logger.Error("上传 diff 产物失败", "run_id", claim.RunID, "error", err)
				l.reportFail(finishCtx, claim, "artifact_upload_failed", err.Error(), "failed", repoClientMetadata, nil)
				return
			}
		}
		repoWorkspace.Cleanup(context.WithoutCancel(parent))
	}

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
		l.reportFail(finishCtx, claim, "cancelled", "用户取消了这次运行。", "cancelled", repoClientMetadata, nil)
	case runErr != nil:
		code, message, outcome := l.classifyRunError(runErr)
		var failure *client.FailureInfo
		if parent.Err() != nil {
			code = "daemon_shutdown"
			message = "daemon 正在退出。"
			outcome = "failed"
		} else {
			l.Logger.Warn("运行失败", "run_id", claim.RunID, "code", code, "error", message)
			failure = buildFailureInfo(runErr)
			l.archiveFailureOutput(finishCtx, claim, runErr)
		}
		l.reportFail(finishCtx, claim, code, message, outcome, repoClientMetadata, failure)
	default:
		result.Delivered = l.Redactor.Redact(result.Delivered)
		result.Summary = l.Redactor.Redact(result.Summary)
		result.NextBrief = l.Redactor.Redact(result.NextBrief)
		for index := range result.OpenQuestions {
			result.OpenQuestions[index] = l.Redactor.Redact(result.OpenQuestions[index])
		}
		if repoMetadata != nil {
			result.RepositoryBranch = repoMetadata.Branch
			result.RepositoryBaseline = repoMetadata.Baseline
			result.RepositoryHead = repoMetadata.Head
		}
		if err := l.completeWithRetry(finishCtx, claim, result); err != nil {
			var apiErr *client.APIError
			if errors.As(err, &apiErr) {
				switch apiErr.Code {
				case "validation_failed":
					l.Logger.Warn("交接内容不完整，已上报失败", "run_id", claim.RunID)
					l.reportFail(finishCtx, claim, "invalid_output", apiErr.Message, "failed", nil, nil)
					return
				case "cancel_requested":
					l.Logger.Info("完成前发现取消请求", "run_id", claim.RunID)
					l.reportFail(finishCtx, claim, "cancelled", "用户取消了这次运行。", "cancelled", nil, nil)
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
	case errors.Is(err, adapter.ErrInvalidInvocation):
		return "invalid_output", message, "failed"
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

func repositoryFailureCode(err error) string {
	switch {
	case errors.Is(err, repository.ErrMissing):
		return "repository_missing"
	case errors.Is(err, repository.ErrBusy):
		return "repository_busy"
	case errors.Is(err, repository.ErrUnsupported):
		return "repository_unsupported"
	default:
		return "repository_error"
	}
}

func repositoryFailureMessage(code string) string {
	switch code {
	case "repository_missing":
		return "daemon 本地没有配置这个仓库的路径。"
	case "repository_busy":
		return "同一仓库正在执行另一个运行。"
	case "repository_unsupported":
		return "daemon 未声明所需的 worktree 能力。"
	default:
		return "仓库初始化失败。"
	}
}

// buildFailureInfo 从执行错误构造失败分类与留档摘要：class 决定 UI 呈现与
// 是否允许自动重试，excerpt 截断到 8KB 进数据库；完整原文另行上传 artifact。
func buildFailureInfo(err error) *client.FailureInfo {
	class, subtype := adapter.ClassifyFailure(err)
	info := &client.FailureInfo{Class: class, Subtype: subtype}
	if raw := strings.TrimSpace(adapter.RawFailureOutput(err)); raw != "" {
		info.Excerpt = truncateRunes(raw, 8192)
	}
	return info
}

// archiveFailureOutput 把完整原始输出作为 failure artifact 上传，
// UI 的「原始输出留档」面板据此展开/下载。失败也在所不惜——不阻断上报。
func (l *Loop) archiveFailureOutput(ctx context.Context, claim *client.Claim, err error) {
	raw := strings.TrimSpace(adapter.RawFailureOutput(err))
	if raw == "" || claim.RunID == "" {
		return
	}
	if uploadErr := l.Client.UploadArtifact(
		ctx, claim.RunID, claim.LeaseID, "failure", "raw-output.txt",
		"text/plain; charset=utf-8", []byte(raw),
	); uploadErr != nil {
		l.Logger.Warn("上传失败留档失败", "run_id", claim.RunID, "error", uploadErr)
	}
}

func (l *Loop) reportFail(
	ctx context.Context, claim *client.Claim, code, message, outcome string,
	repositoryMetadata *client.RepositoryMetadata, failure *client.FailureInfo,
) {
	var lastErr error
	for attempt := 0; attempt < 5; attempt++ {
		if err := l.Client.FailWithRepository(ctx, claim.RunID, claim.LeaseID, code, message, outcome, repositoryMetadata, failure); err == nil {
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
			Citations:          result.Citations,
			Status:             result.Status,
			BlockedBy:          result.BlockedBy,
			Confidence:         result.Confidence,
			Artifacts:          clientArtifacts(result.Artifacts),
			ProcessFiles:       clientArtifacts(result.ProcessFiles),
			Checks:             clientChecks(result.Checks),
			InputTokens:        result.Usage.InputTokens,
			OutputTokens:       result.Usage.OutputTokens,
			CacheReadTokens:    result.Usage.CacheReadTokens,
			CostUSD:            result.Usage.CostUSD,
			ToolCalls:          result.Usage.ToolCalls,
			RepositoryBranch:   result.RepositoryBranch,
			RepositoryBaseline: result.RepositoryBaseline,
			RepositoryHead:     result.RepositoryHead,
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

// deliverableUploadLimit 与 API 侧 25MB 上限留出余量。
const deliverableUploadLimit = 20 << 20

// uploadDeliverables 把契约里 daemon 实测通过的交付物作为 run 产物归档，
// 供网页端在验收向导里直接预览。单个文件超限或读取/上传失败只跳过，
// 不影响 run 的完成上报。
func (l *Loop) uploadDeliverables(
	ctx context.Context, claim *client.Claim, dir string,
	artifacts []adapter.ArtifactDraft, addEvent func(client.Event),
) {
	archived, skipped := 0, 0
	for _, artifact := range artifacts {
		if !artifact.Verified || artifact.Path == "" ||
			artifact.Size <= 0 || artifact.Size > deliverableUploadLimit {
			skipped++
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(artifact.Path)))
		if err != nil || len(data) > deliverableUploadLimit {
			skipped++
			if err != nil {
				l.Logger.Warn("读取交付物失败，跳过归档",
					"run_id", claim.RunID, "path", artifact.Path, "error", err)
			}
			continue
		}
		mimeType := http.DetectContentType(data[:min(len(data), 512)])
		if err := l.Client.UploadArtifact(
			ctx, claim.RunID, claim.LeaseID, "file", artifact.Path, mimeType, data,
		); err != nil {
			skipped++
			l.Logger.Warn("上传交付物失败，跳过归档",
				"run_id", claim.RunID, "path", artifact.Path, "error", err)
			continue
		}
		archived++
	}
	if archived > 0 || skipped > 0 {
		addEvent(structuredClientEvent(
			"status", "交付文件归档",
			fmt.Sprintf("已归档 %d 个交付文件，跳过 %d 个。", archived, skipped), nil,
		))
	}
}

func clientArtifacts(artifacts []adapter.ArtifactDraft) []client.ArtifactResult {
	if len(artifacts) == 0 {
		return nil
	}
	out := make([]client.ArtifactResult, 0, len(artifacts))
	for _, artifact := range artifacts {
		out = append(out, client.ArtifactResult{
			Path:         artifact.Path,
			Kind:         artifact.Kind,
			Description:  artifact.Description,
			SHA256:       artifact.SHA256,
			Size:         artifact.Size,
			Verified:     artifact.Verified,
			HashStatus:   artifact.HashStatus,
			Reclassified: artifact.Reclassified,
		})
	}
	return out
}

func clientChecks(checks []adapter.CheckDraft) []client.CheckResult {
	if len(checks) == 0 {
		return nil
	}
	out := make([]client.CheckResult, 0, len(checks))
	for _, check := range checks {
		out = append(out, client.CheckResult{
			Name:       check.Name,
			Status:     check.Status,
			Evidence:   check.Evidence,
			ReRunnable: check.ReRunnable,
		})
	}
	return out
}

func structuredClientEvent(
	eventType, title, detail string, extra map[string]any,
) client.Event {
	payload := map[string]any{"type": eventType, "title": title}
	if strings.TrimSpace(detail) != "" {
		payload["detail"] = detail
	}
	for key, value := range extra {
		payload[key] = value
	}
	content := title
	if detail != "" {
		content = title + " — " + detail
	}
	return client.Event{
		Kind: "status", Content: truncateRunes(content, 8000), Payload: payload,
	}
}

func redactPayload(redactor *redact.Redactor, payload map[string]any) map[string]any {
	if payload == nil {
		return nil
	}
	redacted := make(map[string]any, len(payload))
	for key, value := range payload {
		redacted[key] = redactValue(redactor, value)
	}
	return redacted
}

func redactValue(redactor *redact.Redactor, value any) any {
	switch typed := value.(type) {
	case string:
		return redactor.Redact(typed)
	case map[string]any:
		return redactPayload(redactor, typed)
	case []any:
		items := make([]any, len(typed))
		for index, item := range typed {
			items[index] = redactValue(redactor, item)
		}
		return items
	default:
		return value
	}
}

func truncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + "…"
}

type eventBatcher struct {
	client       *client.Client
	runID        string
	leaseID      string
	invocationID string
	redactor     *redact.Redactor
	logger       *slog.Logger
	events       chan client.Event
	done         chan struct{}
	mu           sync.Mutex
	closed       bool
}

func newEventBatcher(
	api *client.Client,
	claim *client.Claim,
	redactor *redact.Redactor,
	logger *slog.Logger,
) *eventBatcher {
	return newBatcher(api, claim.RunID, claim.LeaseID, "", redactor, logger)
}

func newInvocationEventBatcher(
	api *client.Client,
	invocationID, leaseID string,
	redactor *redact.Redactor,
	logger *slog.Logger,
) *eventBatcher {
	return newBatcher(api, "", leaseID, invocationID, redactor, logger)
}

func newBatcher(
	api *client.Client,
	runID, leaseID, invocationID string,
	redactor *redact.Redactor,
	logger *slog.Logger,
) *eventBatcher {
	batcher := &eventBatcher{
		client: api, runID: runID, leaseID: leaseID, invocationID: invocationID,
		redactor: redactor, logger: logger,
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
		logAttr, logID := "run_id", b.runID
		if b.invocationID != "" {
			logAttr, logID = "invocation_id", b.invocationID
		}
		for attempt := 0; attempt < 3; attempt++ {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			var err error
			if b.invocationID != "" {
				_, err = b.client.InvocationEvents(ctx, b.invocationID, b.leaseID, batch)
			} else {
				_, err = b.client.Events(ctx, b.runID, b.leaseID, batch)
			}
			cancel()
			if err == nil {
				batch = batch[:0]
				return
			}
			var apiErr *client.APIError
			if errors.As(err, &apiErr) {
				b.logger.Warn("日志上传被拒绝", logAttr, logID, "code", apiErr.Code)
				batch = batch[:0]
				return
			}
			time.Sleep(300 * time.Millisecond)
		}
		b.logger.Warn("日志上传失败，已丢弃这一批", logAttr, logID)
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
