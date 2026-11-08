package main

import (
	"context"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"hotpotato/daemon/internal/adapter"
	"hotpotato/daemon/internal/client"
	"hotpotato/daemon/internal/config"
	"hotpotato/daemon/internal/loop"
	"hotpotato/daemon/internal/redact"
	"hotpotato/daemon/internal/repository"
	"hotpotato/daemon/internal/sandbox"
)

func main() {
	cfg, err := config.Load(os.Args[1:])
	if err != nil {
		slog.Error("配置无效", "error", err)
		os.Exit(1)
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	timeout := cfg.RunTimeout
	var launcher *sandbox.Launcher
	var hostRuntime string
	if cfg.SandboxMode == sandbox.ModeContainer {
		launcher = sandbox.New(cfg.SandboxSettings())
		validateCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		if err := launcher.ValidateImages(validateCtx, cfg.SandboxImageList()); err != nil {
			cancel()
			logger.Error("容器沙箱不可用，daemon 退出", "error", err)
			os.Exit(1)
		}
		if err := launcher.CleanupOrphans(validateCtx); err != nil {
			logger.Warn("清理残留沙箱容器失败", "error", err)
		}
		cancel()
		hostRuntime, err = sandbox.ResolveRuntime(cfg.SandboxRuntime)
		if err != nil {
			logger.Error("容器运行时不可用，daemon 退出", "error", err)
			os.Exit(1)
		}
		if cfg.SandboxTimeout > 0 {
			timeout = cfg.SandboxTimeout
		}
	}

	adapters := make(map[string]adapter.Adapter, len(cfg.AdapterSpecs))
	adapterIDs := make([]string, 0, len(cfg.AdapterSpecs))
	for id, spec := range cfg.AdapterSpecs {
		adapterIDs = append(adapterIDs, id)
		if id == "fake" || spec.CLI == "fake" {
			fake := adapter.NewFakeAdapter()
			if raw := os.Getenv("HP_FAKE_ADAPTER_DELAY_MS"); raw != "" {
				if millis, err := strconv.Atoi(raw); err == nil && millis > 0 {
					fake.Delay = time.Duration(millis) * time.Millisecond
				}
			}
			adapters[id] = fake
			continue
		}
		cliPath := spec.CLI
		if launcher != nil {
			cliPath = hostRuntime
		}
		var cli *adapter.ClaudeCodeAdapter
		switch id {
		case "codex":
			cli = adapter.NewCodexAdapter(cliPath, spec.Args, timeout)
		default:
			cli = adapter.NewClaudeCodeAdapter(cliPath, spec.Args, timeout)
		}
		if launcher != nil {
			image := cfg.SandboxImageFor(id)
			containerCLI := filepath.Base(strings.TrimSpace(spec.CLI))
			cli.CommandFactory = func(inv adapter.Invocation, executable string, args []string) (*exec.Cmd, error) {
				return launcher.CommandFor(
					inv.RunID, inv.WorkspaceID, inv.WorkDir,
					image, containerCLI, executable, args,
				)
			}
		}
		adapters[id] = cli
	}
	sort.Strings(adapterIDs)
	var primary adapter.Adapter
	if len(adapterIDs) > 0 {
		primary = adapters[adapterIDs[0]]
	}

	repoMap, err := repository.LoadMap(cfg.RepoMap)
	if err != nil {
		logger.Error("仓库映射无效，daemon 退出", "error", err)
		os.Exit(1)
	}
	repositories := repository.New(repoMap, cfg.WorktreeRoot, cfg.ExecutionMode)

	api := client.New(cfg.ServerURL, cfg.RuntimeToken)
	api.Capabilities = repositories.Capabilities()
	api.Adapters = adapterIDs
	if cfg.SandboxMode == sandbox.ModeContainer {
		api.SandboxKind = sandbox.ModeContainer
		if images := cfg.SandboxImageList(); len(images) > 0 {
			api.SandboxRef = images[0]
		}
	}
	runner := loop.New(
		api, primary, cfg, logger,
		redact.New(cfg.RuntimeToken),
	)
	runner.Adapters = adapters
	runner.Repos = repositories

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if cfg.AllowDangerousArgs {
		logger.Warn("已允许危险自动批准参数；请确认只在本机受控环境使用",
			"adapters", strings.Join(adapterIDs, ","))
	}
	logger.Info("daemon 已启动",
		"instance", cfg.InstanceID,
		"server", cfg.ServerURL,
		"adapters", strings.Join(adapterIDs, ","),
		"sandbox", cfg.SandboxMode,
		"repository_mode", cfg.ExecutionMode,
		"work_root", cfg.WorkRoot,
	)
	runner.Run(ctx)
	logger.Info("daemon 已停止")
}
