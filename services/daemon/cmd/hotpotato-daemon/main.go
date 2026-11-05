package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"hotpotato/daemon/internal/adapter"
	"hotpotato/daemon/internal/client"
	"hotpotato/daemon/internal/config"
	"hotpotato/daemon/internal/loop"
	"hotpotato/daemon/internal/redact"
)

func main() {
	cfg, err := config.Load(os.Args[1:])
	if err != nil {
		slog.Error("配置无效", "error", err)
		os.Exit(1)
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	var agent adapter.Adapter
	switch cfg.Adapter {
	case "fake":
		fake := adapter.NewFakeAdapter()
		if raw := os.Getenv("HP_FAKE_ADAPTER_DELAY_MS"); raw != "" {
			if millis, err := strconv.Atoi(raw); err == nil && millis > 0 {
				fake.Delay = time.Duration(millis) * time.Millisecond
			}
		}
		agent = fake
	default:
		agent = adapter.NewClaudeCodeAdapter(cfg.CLIPath, cfg.CLIArgs, cfg.RunTimeout)
	}

	api := client.New(cfg.ServerURL, cfg.RuntimeToken)
	runner := loop.New(
		api, agent, cfg, logger,
		redact.New(cfg.RuntimeToken),
	)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if cfg.AllowDangerousArgs {
		logger.Warn("已允许危险自动批准参数；请确认只在本机受控环境使用",
			"adapter", agent.Name())
	}
	logger.Info("daemon 已启动",
		"server", cfg.ServerURL,
		"adapter", agent.Name(),
		"work_root", cfg.WorkRoot,
	)
	runner.Run(ctx)
	logger.Info("daemon 已停止")
}
