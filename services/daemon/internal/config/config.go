package config

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Config struct {
	ServerURL          string
	RuntimeToken       string
	WorkRoot           string
	CLIPath            string
	CLIArgs            []string
	Adapter            string
	AllowDangerousArgs bool
	RunTimeout         time.Duration
}

type fileConfig struct {
	ServerURL          string   `json:"server_url"`
	RuntimeToken       string   `json:"runtime_token"`
	WorkRoot           string   `json:"work_root"`
	CLIPath            string   `json:"cli_path"`
	CLIArgs            []string `json:"cli_args"`
	Adapter            string   `json:"adapter"`
	AllowDangerousArgs bool     `json:"allow_dangerous_args"`
}

func Load(args []string) (Config, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Config{}, err
	}
	defaultConfigPath := filepath.Join(home, ".hotpotato", "daemon.json")
	defaultWorkRoot := filepath.Join(home, ".hotpotato", "runs")

	fs := flag.NewFlagSet("hotpotato-daemon", flag.ContinueOnError)
	configPath := fs.String("config", defaultConfigPath, "daemon 配置文件路径")
	server := fs.String("server", "", "Hot Potato API 地址")
	token := fs.String("token", "", "Runtime token")
	workRoot := fs.String("work-root", "", "每次运行的本地目录根路径")
	cliPath := fs.String("cli", "", "Agent CLI 路径")
	cliArgsJSON := fs.String("cli-args", "", "CLI 参数 JSON 数组，例如 [\"-p\"]")
	adapterName := fs.String("adapter", "", "适配器：claude 或 fake")
	allowDangerous := fs.Bool("allow-dangerous-args", false, "允许包含危险自动批准参数的 CLI 配置")
	runTimeout := fs.Duration("run-timeout", 0, "单次运行超时，例如 30m")
	version := fs.Bool("version", false, "打印版本并退出")
	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}
	if *version {
		fmt.Println("hotpotato-daemon dev")
		os.Exit(0)
	}

	cfg := Config{
		WorkRoot:   defaultWorkRoot,
		CLIPath:    "claude",
		CLIArgs:    []string{"-p"},
		Adapter:    "claude",
		RunTimeout: 30 * time.Minute,
	}

	if data, err := os.ReadFile(*configPath); err == nil {
		var file fileConfig
		if err := json.Unmarshal(data, &file); err != nil {
			return Config{}, fmt.Errorf("解析 daemon 配置失败: %w", err)
		}
		applyFile(&cfg, file)
	} else if !errors.Is(err, os.ErrNotExist) {
		return Config{}, fmt.Errorf("读取 daemon 配置失败: %w", err)
	}

	if v := strings.TrimSpace(os.Getenv("HP_SERVER_URL")); v != "" {
		cfg.ServerURL = v
	}
	if v := strings.TrimSpace(os.Getenv("HP_RUNTIME_TOKEN")); v != "" {
		cfg.RuntimeToken = v
	}
	if v := strings.TrimSpace(os.Getenv("HP_DAEMON_WORK_ROOT")); v != "" {
		cfg.WorkRoot = v
	}
	if v := strings.TrimSpace(os.Getenv("HP_AGENT_CLI")); v != "" {
		cfg.CLIPath = v
	}
	if v := strings.TrimSpace(os.Getenv("HP_AGENT_CLI_ARGS")); v != "" {
		var parsed []string
		if err := json.Unmarshal([]byte(v), &parsed); err != nil {
			return Config{}, fmt.Errorf("HP_AGENT_CLI_ARGS 必须是 JSON 字符串数组: %w", err)
		}
		cfg.CLIArgs = parsed
	}
	if v := strings.TrimSpace(os.Getenv("HP_AGENT_ADAPTER")); v != "" {
		cfg.Adapter = v
	}

	if *server != "" {
		cfg.ServerURL = *server
	}
	if *token != "" {
		cfg.RuntimeToken = *token
	}
	if *workRoot != "" {
		cfg.WorkRoot = *workRoot
	}
	if *cliPath != "" {
		cfg.CLIPath = *cliPath
	}
	if *cliArgsJSON != "" {
		var parsed []string
		if err := json.Unmarshal([]byte(*cliArgsJSON), &parsed); err != nil {
			return Config{}, fmt.Errorf("-cli-args 必须是 JSON 字符串数组: %w", err)
		}
		cfg.CLIArgs = parsed
	}
	if *adapterName != "" {
		cfg.Adapter = *adapterName
	}
	if *allowDangerous {
		cfg.AllowDangerousArgs = true
	}
	if *runTimeout > 0 {
		cfg.RunTimeout = *runTimeout
	}

	cfg.ServerURL = strings.TrimRight(strings.TrimSpace(cfg.ServerURL), "/")
	if cfg.ServerURL == "" {
		return Config{}, errors.New("缺少 --server 或 HP_SERVER_URL")
	}
	if strings.TrimSpace(cfg.RuntimeToken) == "" {
		return Config{}, errors.New("缺少 --token 或 HP_RUNTIME_TOKEN")
	}
	switch cfg.Adapter {
	case "claude", "fake":
	default:
		return Config{}, errors.New("适配器只能是 claude 或 fake")
	}
	if cfg.Adapter == "claude" && hasDangerousArgs(cfg.CLIArgs) && !cfg.AllowDangerousArgs {
		return Config{}, errors.New("CLI 参数包含自动批准权限选项；确认风险后使用 --allow-dangerous-args")
	}
	return cfg, nil
}

func applyFile(cfg *Config, file fileConfig) {
	if file.ServerURL != "" {
		cfg.ServerURL = file.ServerURL
	}
	if file.RuntimeToken != "" {
		cfg.RuntimeToken = file.RuntimeToken
	}
	if file.WorkRoot != "" {
		cfg.WorkRoot = file.WorkRoot
	}
	if file.CLIPath != "" {
		cfg.CLIPath = file.CLIPath
	}
	if file.CLIArgs != nil {
		cfg.CLIArgs = file.CLIArgs
	}
	if file.Adapter != "" {
		cfg.Adapter = file.Adapter
	}
	if file.AllowDangerousArgs {
		cfg.AllowDangerousArgs = true
	}
}

func hasDangerousArgs(args []string) bool {
	for _, arg := range args {
		lower := strings.ToLower(arg)
		if lower == "--yolo" ||
			strings.Contains(lower, "dangerously-skip-permissions") ||
			strings.Contains(lower, "bypasspermissions") {
			return true
		}
	}
	return false
}
