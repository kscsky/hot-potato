package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"path"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"hotpotato/daemon/internal/adapter"
	"hotpotato/daemon/internal/bind"
	"hotpotato/daemon/internal/client"
	"hotpotato/daemon/internal/config"
	"hotpotato/daemon/internal/loop"
	"hotpotato/daemon/internal/mcpproxy"
	"hotpotato/daemon/internal/redact"
	"hotpotato/daemon/internal/repository"
	"hotpotato/daemon/internal/sandbox"
)

func main() {
	for _, arg := range os.Args[1:] {
		if arg == "--version" || arg == "-version" || arg == "version" {
			fmt.Println(loop.Version)
			return
		}
	}
	if len(os.Args) > 1 && os.Args[1] == "mcp-proxy" {
		os.Exit(mcpproxy.Run(os.Args[2:]))
	}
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

	adapterVersions := map[string]string{}
	if cfg.AutoAdapters {
		probeCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		detected := adapter.DetectAutoAdapters(probeCtx)
		cancel()
		cfg.AdapterSpecs = map[string]config.AdapterSpec{}
		detectedIDs := make([]string, 0, len(detected))
		for _, item := range detected {
			cfg.AdapterSpecs[item.ID] = config.AdapterSpec{CLI: item.CLI, Args: item.Args}
			adapterVersions[item.ID] = item.Version
			detectedIDs = append(detectedIDs, item.ID)
		}
		logger.Info("自动探测适配器", "detected", strings.Join(detectedIDs, ","))
	} else {
		for id, spec := range cfg.AdapterSpecs {
			if id == "fake" || spec.CLI == "fake" {
				adapterVersions[id] = "fake"
				continue
			}
			probeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			if version, err := adapter.ProbeVersion(probeCtx, spec.CLI); err == nil {
				adapterVersions[id] = version
			}
			cancel()
		}
	}

	if cfg.AutoAdapters && cfg.SandboxMode == sandbox.ModeContainer && launcher != nil {
		if cfg.SandboxImages == nil {
			cfg.SandboxImages = map[string]string{}
		}
		for id := range cfg.AdapterSpecs {
			if (id == "claude" || id == "codex") &&
				strings.TrimSpace(cfg.SandboxImageFor(id)) == "" {
				cfg.SandboxImages[id] = "hotpotato-sandbox:" + id
			}
		}
		validateCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		if err := launcher.ValidateImages(validateCtx, cfg.SandboxImageList()); err != nil {
			cancel()
			logger.Error("自动探测到的适配器缺少沙箱镜像", "error", err)
			os.Exit(1)
		}
		cancel()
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
			fake.WithArtifact = os.Getenv("HP_FAKE_ADAPTER_ARTIFACT") == "1"
			adapters[id] = fake
			continue
		}
		image := ""
		if launcher != nil {
			image = cfg.SandboxImageFor(id)
		}
		cliPath := spec.CLI
		if image != "" {
			cliPath = hostRuntime
		}
		adapterArgs := spec.Args
		if id == "claude" && image != "" {
			adapterArgs = sandboxClaudeArgs(adapterArgs)
		}
		cli := adapter.NewForID(id, cliPath, adapterArgs, timeout)
		if launcher != nil {
			if image == "" {
				logger.Warn("适配器没有沙箱镜像，将直接在本机执行", "adapter", id)
			} else {
				containerCLI := containerExecutableName(spec.CLI)
				cli.CommandFactory = func(inv adapter.Invocation, executable string, args []string) (*exec.Cmd, error) {
					return launcher.CommandFor(
						inv.RunID, inv.WorkspaceID, inv.WorkDir,
						image, containerCLI, executable, args,
					)
				}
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
	bindStore := bind.NewStore(cfg.RepoBindingsPath)
	bindings, err := bindStore.Load()
	if err != nil {
		logger.Warn("读取仓库绑定失败，忽略已有绑定", "error", err)
		bindings = map[string]string{}
	}
	// 本地绑定页写入的持久化绑定优先于 --repo-map 的静态配置。
	for id, path := range bindings {
		repoMap[id] = path
	}
	repositories := repository.New(repoMap, cfg.WorktreeRoot, cfg.ExecutionMode)

	api := client.New(cfg.ServerURL, cfg.RuntimeToken)
	api.SetInsecureSkipVerify(cfg.InsecureSkipVerify)
	api.RepositorySnapshot = repositories.Snapshot
	api.Capabilities = repositories.Capabilities()
	api.Capabilities["mcp"] = true
	api.Adapters = adapterIDs
	api.AdapterVersions = adapterVersions
	for _, entry := range adapters {
		cli, ok := entry.(*adapter.ClaudeCodeAdapter)
		if !ok {
			continue
		}
		cli.ContextLoader = func(
			ctx context.Context, inv adapter.Invocation,
		) ([]adapter.CommentRef, error) {
			view, err := api.RunContext(ctx, inv.RunID, inv.LeaseID)
			if err != nil {
				return nil, err
			}
			comments := make([]adapter.CommentRef, 0, len(view.Comments))
			for _, comment := range view.Comments {
				comments = append(comments, adapter.CommentRef{
					Author: comment.Author, Body: comment.Body,
					CreatedAt: comment.CreatedAt,
				})
			}
			return comments, nil
		}
	}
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

	if cfg.BindAddr != "" {
		bindServer := bind.NewServer(repositories, bindStore, api, cfg.WorkRoot, logger)
		go func() {
			if err := bindServer.Run(ctx, cfg.BindAddr); err != nil {
				logger.Warn("本地绑定服务已停止", "addr", cfg.BindAddr, "error", err)
			}
		}()
		logger.Info("本地仓库绑定页面已启动", "url", "http://"+cfg.BindAddr)
	}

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

// Container images install the CLI under its Unix command name. Host discovery
// on Windows resolves something like claude.exe or codex.cmd; passing that
// name into the container makes the node entrypoint treat it as a JS module.
func sandboxClaudeArgs(args []string) []string {
	if hasArg(args, "--dangerously-skip-permissions") || hasArg(args, "--yolo") {
		return args
	}
	mode := ""
	out := make([]string, 0, len(args)+4)
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--permission-mode" && index+1 < len(args) {
			mode = args[index+1]
			index++
			continue
		}
		if strings.HasPrefix(arg, "--permission-mode=") {
			mode = strings.TrimPrefix(arg, "--permission-mode=")
			continue
		}
		out = append(out, arg)
	}
	// Variadic options such as --allowedTools must not be last: the prompt is
	// appended after these args, and Claude would consume it as a tool name.
	if !hasArg(out, "--allowedTools") && !hasArg(out, "--allowed-tools") {
		out = append(out, "--allowedTools", "Bash Read Glob Grep Write Edit")
	}
	if mode == "" {
		mode = "acceptEdits"
	}
	return append(out, "--permission-mode", mode)
}

func hasArg(args []string, name string) bool {
	for _, arg := range args {
		if arg == name || strings.HasPrefix(arg, name+"=") {
			return true
		}
	}
	return false
}

func containerExecutableName(cli string) string {
	base := path.Base(strings.ReplaceAll(strings.TrimSpace(cli), `\`, "/"))
	ext := path.Ext(base)
	switch strings.ToLower(ext) {
	case ".exe", ".cmd", ".bat", ".ps1":
		return strings.TrimSuffix(base, ext)
	default:
		return base
	}
}
