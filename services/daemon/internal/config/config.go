package config

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"hotpotato/daemon/internal/sandbox"
)

type Config struct {
	ServerURL          string
	RuntimeToken       string
	WorkRoot           string
	CLIPath            string
	CLIArgs            []string
	Adapter            string
	AdapterSpecs       map[string]AdapterSpec
	AutoAdapters       bool
	AllowDangerousArgs bool
	RunTimeout         time.Duration
	ClarifyTimeout     time.Duration
	InstanceID         string
	InsecureSkipVerify bool
	SandboxMode        string
	SandboxRuntime     string
	SandboxImage       string
	SandboxImages      map[string]string
	SandboxNetwork     string
	SandboxMemory      string
	SandboxCPUs        string
	SandboxPIDs        string
	SandboxTimeout     time.Duration
	RepoMap            string
	RepoCacheDir       string
	WorktreeRoot       string
	ExecutionMode      string
	// BindAddr 是本地绑定页面的监听地址；只应绑定回环地址，置空表示关闭。
	BindAddr string
	// RepoBindingsPath 是绑定关系（仓库 ID → 本地路径）的持久化文件。
	RepoBindingsPath string
}

type AdapterSpec struct {
	CLI  string   `json:"cli"`
	Args []string `json:"args"`
}

type fileConfig struct {
	ServerURL          string                 `json:"server_url"`
	RuntimeToken       string                 `json:"runtime_token"`
	WorkRoot           string                 `json:"work_root"`
	CLIPath            string                 `json:"cli_path"`
	CLIArgs            []string               `json:"cli_args"`
	Adapter            string                 `json:"adapter"`
	Adapters           map[string]AdapterSpec `json:"adapters"`
	AllowDangerousArgs bool                   `json:"allow_dangerous_args"`
	InsecureSkipVerify bool                   `json:"insecure_skip_verify"`
	ClarifyTimeout     string                 `json:"clarify_timeout"`
	InstanceID         string                 `json:"instance_id"`
	SandboxMode        string                 `json:"sandbox"`
	SandboxRuntime     string                 `json:"sandbox_runtime"`
	SandboxImage       string                 `json:"sandbox_image"`
	SandboxImages      map[string]string      `json:"sandbox_images"`
	SandboxNetwork     string                 `json:"sandbox_network"`
	SandboxMemory      string                 `json:"sandbox_memory"`
	SandboxCPUs        string                 `json:"sandbox_cpus"`
	SandboxPIDs        string                 `json:"sandbox_pids"`
	SandboxTimeout     string                 `json:"sandbox_timeout"`
	RepoMap            string                 `json:"repo_map"`
	RepoCacheDir       string                 `json:"repo_cache_dir"`
	WorktreeRoot       string                 `json:"worktree_root"`
	ExecutionMode      string                 `json:"execution_mode"`
	BindAddr           string                 `json:"bind_addr"`
	RepoBindingsPath   string                 `json:"repo_bindings_path"`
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
	adaptersJSON := fs.String("adapters", "", `多适配器映射 JSON，例如 {"claude":{"cli":"claude","args":["-p"]}}`)
	allowDangerous := fs.Bool("allow-dangerous-args", false, "允许包含危险自动批准参数的 CLI 配置")
	insecureSkipVerify := fs.Bool("insecure-skip-verify", false, "跳过服务端 TLS 证书校验（仅自签名开发环境）")
	runTimeout := fs.Duration("run-timeout", 0, "单次运行超时，例如 60m")
	clarifyTimeout := fs.Duration("clarify-timeout", 0, "预检/澄清单次超时，例如 3m")
	sandboxMode := fs.String("sandbox", "", "沙箱模式：none 或 container")
	sandboxRuntime := fs.String("sandbox-runtime", "", "容器运行时：docker 或 podman")
	sandboxImage := fs.String("sandbox-image", "", "沙箱镜像（镜像内必须已安装 CLI）")
	sandboxImagesJSON := fs.String("sandbox-images", "", `每适配器镜像 JSON，例如 {"claude":"hotpotato-sandbox:claude","codex":"hotpotato-sandbox:codex"}`)
	sandboxNetwork := fs.String("sandbox-network", "", "容器网络：bridge 或 none")
	sandboxMemory := fs.String("sandbox-memory", "", "容器内存上限，例如 2g")
	sandboxCPUs := fs.String("sandbox-cpus", "", "容器 CPU 上限，例如 2")
	sandboxPIDs := fs.String("sandbox-pids", "", "容器进程数上限")
	sandboxTimeout := fs.Duration("sandbox-timeout", 0, "沙箱单次运行超时")
	instanceID := fs.String("instance-id", "", "daemon 实例标识")
	repoMap := fs.String("repo-map", "", "仓库路径映射：JSON 字符串或 JSON 文件")
	repoCacheDir := fs.String("repo-cache-dir", "", "远端仓库缓存目录（可选）")
	worktreeRoot := fs.String("worktree-root", "", "worktree 根目录")
	executionMode := fs.String("execution-mode", "", "仓库执行模式：worktree 或 direct")
	bindAddr := fs.String("bind-addr", "", "本地仓库绑定页面监听地址（默认 127.0.0.1:18765，置空关闭）")
	repoBindings := fs.String("repo-bindings", "", "仓库绑定持久化文件路径")
	version := fs.Bool("version", false, "打印版本并退出")
	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}
	if *version {
		fmt.Println("hotpotato-daemon dev")
		os.Exit(0)
	}

	hostname, _ := os.Hostname()
	if strings.TrimSpace(hostname) == "" {
		hostname = "daemon"
	}
	cfg := Config{
		WorkRoot:         defaultWorkRoot,
		CLIPath:          "claude",
		CLIArgs:          []string{"-p"},
		Adapter:          "claude",
		RunTimeout:       60 * time.Minute,
		ClarifyTimeout:   3 * time.Minute,
		InstanceID:       hostname + "-" + strconv.Itoa(os.Getpid()),
		SandboxMode:      "none",
		SandboxRuntime:   "docker",
		SandboxImages:    map[string]string{},
		SandboxNetwork:   "bridge",
		SandboxMemory:    "2g",
		SandboxCPUs:      "2",
		SandboxPIDs:      "512",
		SandboxTimeout:   60 * time.Minute,
		WorktreeRoot:     filepath.Join(os.TempDir(), "hotpotato-worktrees"),
		ExecutionMode:    "worktree",
		BindAddr:         "127.0.0.1:18765",
		RepoBindingsPath: filepath.Join(home, ".hotpotato", "repo-bindings.json"),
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
	if v := strings.TrimSpace(os.Getenv("HP_ADAPTERS")); v != "" {
		if strings.EqualFold(v, "auto") {
			cfg.AutoAdapters = true
			cfg.AdapterSpecs = nil
		} else {
			specs, err := parseAdapterSpecs(v)
			if err != nil {
				return Config{}, fmt.Errorf("HP_ADAPTERS 无效: %w", err)
			}
			cfg.AdapterSpecs = specs
		}
	}
	if v := strings.TrimSpace(os.Getenv("HP_INSTANCE_ID")); v != "" {
		cfg.InstanceID = v
	}
	if v := strings.TrimSpace(os.Getenv("HP_AGENT_SANDBOX")); v != "" {
		cfg.SandboxMode = v
	}
	if v := strings.TrimSpace(os.Getenv("HP_SANDBOX_RUNTIME")); v != "" {
		cfg.SandboxRuntime = v
	}
	if v := strings.TrimSpace(os.Getenv("HP_SANDBOX_IMAGE")); v != "" {
		cfg.SandboxImage = v
	}
	if v := strings.TrimSpace(os.Getenv("HP_SANDBOX_IMAGES")); v != "" {
		images, err := parseSandboxImages(v)
		if err != nil {
			return Config{}, fmt.Errorf("HP_SANDBOX_IMAGES 无效: %w", err)
		}
		cfg.SandboxImages = images
	}
	if v := strings.TrimSpace(os.Getenv("HP_SANDBOX_NETWORK")); v != "" {
		cfg.SandboxNetwork = v
	}
	if v := strings.TrimSpace(os.Getenv("HP_SANDBOX_MEMORY")); v != "" {
		cfg.SandboxMemory = v
	}
	if v := strings.TrimSpace(os.Getenv("HP_SANDBOX_CPUS")); v != "" {
		cfg.SandboxCPUs = v
	}
	if v := strings.TrimSpace(os.Getenv("HP_SANDBOX_PIDS")); v != "" {
		cfg.SandboxPIDs = v
	}
	if v := strings.TrimSpace(os.Getenv("HP_SANDBOX_TIMEOUT")); v != "" {
		parsed, err := time.ParseDuration(v)
		if err != nil {
			return Config{}, fmt.Errorf("HP_SANDBOX_TIMEOUT 无效: %w", err)
		}
		cfg.SandboxTimeout = parsed
	}
	if v := os.Getenv("HP_REPO_MAP"); strings.TrimSpace(v) != "" {
		cfg.RepoMap = v
	}
	if v := strings.TrimSpace(os.Getenv("HP_REPO_CACHE_DIR")); v != "" {
		cfg.RepoCacheDir = v
	}
	if v := strings.TrimSpace(os.Getenv("HP_WORKTREE_ROOT")); v != "" {
		cfg.WorktreeRoot = v
	}
	if v := strings.TrimSpace(os.Getenv("HP_EXECUTION_MODE")); v != "" {
		cfg.ExecutionMode = v
	}
	if v := strings.TrimSpace(os.Getenv("HP_BIND_ADDR")); v != "" {
		cfg.BindAddr = v
	}
	if v := strings.TrimSpace(os.Getenv("HP_REPO_BINDINGS")); v != "" {
		cfg.RepoBindingsPath = v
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
	if *adaptersJSON != "" {
		if strings.EqualFold(strings.TrimSpace(*adaptersJSON), "auto") {
			cfg.AutoAdapters = true
			cfg.AdapterSpecs = nil
		} else {
			specs, err := parseAdapterSpecs(*adaptersJSON)
			if err != nil {
				return Config{}, fmt.Errorf("-adapters 无效: %w", err)
			}
			cfg.AdapterSpecs = specs
		}
	}
	if *allowDangerous {
		cfg.AllowDangerousArgs = true
	}
	if *insecureSkipVerify || os.Getenv("HP_INSECURE_SKIP_VERIFY") == "1" {
		cfg.InsecureSkipVerify = true
	}
	if v := strings.TrimSpace(os.Getenv("HP_CLARIFY_TIMEOUT")); v != "" {
		parsed, err := time.ParseDuration(v)
		if err != nil {
			return Config{}, fmt.Errorf("HP_CLARIFY_TIMEOUT 无效: %w", err)
		}
		cfg.ClarifyTimeout = parsed
	}
	if *runTimeout > 0 {
		cfg.RunTimeout = *runTimeout
	}
	if *clarifyTimeout > 0 {
		cfg.ClarifyTimeout = *clarifyTimeout
	}
	if *instanceID != "" {
		cfg.InstanceID = *instanceID
	}
	if *sandboxMode != "" {
		cfg.SandboxMode = *sandboxMode
	}
	if *sandboxRuntime != "" {
		cfg.SandboxRuntime = *sandboxRuntime
	}
	if *sandboxImage != "" {
		cfg.SandboxImage = *sandboxImage
	}
	if *sandboxImagesJSON != "" {
		images, err := parseSandboxImages(*sandboxImagesJSON)
		if err != nil {
			return Config{}, fmt.Errorf("-sandbox-images 无效: %w", err)
		}
		cfg.SandboxImages = images
	}
	if *sandboxNetwork != "" {
		cfg.SandboxNetwork = *sandboxNetwork
	}
	if *sandboxMemory != "" {
		cfg.SandboxMemory = *sandboxMemory
	}
	if *sandboxCPUs != "" {
		cfg.SandboxCPUs = *sandboxCPUs
	}
	if *sandboxPIDs != "" {
		cfg.SandboxPIDs = *sandboxPIDs
	}
	if *sandboxTimeout > 0 {
		cfg.SandboxTimeout = *sandboxTimeout
	}
	if *repoMap != "" {
		cfg.RepoMap = *repoMap
	}
	if *repoCacheDir != "" {
		cfg.RepoCacheDir = *repoCacheDir
	}
	if *worktreeRoot != "" {
		cfg.WorktreeRoot = *worktreeRoot
	}
	if *executionMode != "" {
		cfg.ExecutionMode = *executionMode
	}
	if *bindAddr != "" {
		cfg.BindAddr = *bindAddr
	}
	if *repoBindings != "" {
		cfg.RepoBindingsPath = *repoBindings
	}

	cfg.ServerURL = strings.TrimRight(strings.TrimSpace(cfg.ServerURL), "/")
	if cfg.ServerURL == "" {
		return Config{}, errors.New("缺少 --server 或 HP_SERVER_URL")
	}
	if strings.TrimSpace(cfg.RuntimeToken) == "" {
		return Config{}, errors.New("缺少 --token 或 HP_RUNTIME_TOKEN")
	}
	switch cfg.Adapter {
	case "claude", "codex", "gemini", "deepseek", "pi", "fake":
	default:
		return Config{}, errors.New("适配器只能是 claude、codex 或 fake")
	}
	if len(cfg.AdapterSpecs) == 0 && !cfg.AutoAdapters {
		cfg.AdapterSpecs = map[string]AdapterSpec{
			cfg.Adapter: {CLI: cfg.CLIPath, Args: cfg.CLIArgs},
		}
	}
	for id, spec := range cfg.AdapterSpecs {
		if strings.TrimSpace(id) == "" {
			return Config{}, errors.New("适配器 ID 不能为空")
		}
		switch id {
		case "claude", "codex", "gemini", "deepseek", "pi", "fake":
		default:
			return Config{}, fmt.Errorf("未注册的适配器 %s；当前支持 claude、codex 或 fake", id)
		}
		if id != "fake" && strings.TrimSpace(spec.CLI) == "" {
			return Config{}, fmt.Errorf("适配器 %s 缺少 cli", id)
		}
		if hasDangerousArgs(spec.Args) && !cfg.AllowDangerousArgs {
			return Config{}, fmt.Errorf("适配器 %s 的 CLI 参数包含自动批准权限选项；确认风险后使用 --allow-dangerous-args", id)
		}
	}
	if cfg.SandboxMode != "none" && cfg.SandboxMode != "container" {
		return Config{}, errors.New("--sandbox 只能是 none 或 container")
	}
	if cfg.SandboxRuntime != "docker" && cfg.SandboxRuntime != "podman" {
		return Config{}, errors.New("--sandbox-runtime 只能是 docker 或 podman")
	}
	if cfg.SandboxMode == "container" {
		for id := range cfg.AdapterSpecs {
			if id == "fake" {
				continue
			}
			if strings.TrimSpace(cfg.SandboxImageFor(id)) == "" {
				return Config{}, fmt.Errorf(
					"sandbox=container 时适配器 %s 缺少镜像；使用 --sandbox-images 配置",
					id,
				)
			}
		}
	}
	if cfg.SandboxNetwork != "bridge" && cfg.SandboxNetwork != "none" {
		return Config{}, errors.New("--sandbox-network 只能是 bridge 或 none")
	}
	if cfg.SandboxTimeout <= 0 {
		return Config{}, errors.New("--sandbox-timeout 必须为正数")
	}
	if cfg.ClarifyTimeout <= 0 {
		return Config{}, errors.New("--clarify-timeout 必须为正数")
	}
	if cfg.ExecutionMode != "worktree" && cfg.ExecutionMode != "direct" {
		return Config{}, errors.New("--execution-mode 只能是 worktree 或 direct")
	}
	if cfg.BindAddr != "" {
		host, _, err := net.SplitHostPort(cfg.BindAddr)
		if err != nil {
			return Config{}, fmt.Errorf("--bind-addr 无效: %w", err)
		}
		ip := net.ParseIP(host)
		if ip == nil || !ip.IsLoopback() {
			return Config{}, errors.New("--bind-addr 只允许监听回环地址（如 127.0.0.1:18765）")
		}
	}
	return cfg, nil
}

func (c Config) SandboxSettings() sandbox.Settings {
	return sandbox.Settings{
		Runtime:      c.SandboxRuntime,
		Image:        c.SandboxImage,
		Network:      c.SandboxNetwork,
		Memory:       c.SandboxMemory,
		CPUs:         c.SandboxCPUs,
		PIDs:         c.SandboxPIDs,
		ContainerCLI: c.CLIPath,
		InstanceID:   c.InstanceID,
	}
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
	if file.Adapters != nil {
		cfg.AdapterSpecs = file.Adapters
	}
	if file.AllowDangerousArgs {
		cfg.AllowDangerousArgs = true
	}
	if file.InsecureSkipVerify {
		cfg.InsecureSkipVerify = true
	}
	if file.ClarifyTimeout != "" {
		if parsed, err := time.ParseDuration(file.ClarifyTimeout); err == nil {
			cfg.ClarifyTimeout = parsed
		}
	}
	if file.InstanceID != "" {
		cfg.InstanceID = file.InstanceID
	}
	if file.SandboxMode != "" {
		cfg.SandboxMode = file.SandboxMode
	}
	if file.SandboxRuntime != "" {
		cfg.SandboxRuntime = file.SandboxRuntime
	}
	if file.SandboxImage != "" {
		cfg.SandboxImage = file.SandboxImage
	}
	if file.SandboxImages != nil {
		cfg.SandboxImages = file.SandboxImages
	}
	if file.SandboxNetwork != "" {
		cfg.SandboxNetwork = file.SandboxNetwork
	}
	if file.SandboxMemory != "" {
		cfg.SandboxMemory = file.SandboxMemory
	}
	if file.SandboxCPUs != "" {
		cfg.SandboxCPUs = file.SandboxCPUs
	}
	if file.SandboxPIDs != "" {
		cfg.SandboxPIDs = file.SandboxPIDs
	}
	if file.SandboxTimeout != "" {
		if parsed, err := time.ParseDuration(file.SandboxTimeout); err == nil {
			cfg.SandboxTimeout = parsed
		}
	}
	if file.RepoMap != "" {
		cfg.RepoMap = file.RepoMap
	}
	if file.RepoCacheDir != "" {
		cfg.RepoCacheDir = file.RepoCacheDir
	}
	if file.WorktreeRoot != "" {
		cfg.WorktreeRoot = file.WorktreeRoot
	}
	if file.ExecutionMode != "" {
		cfg.ExecutionMode = file.ExecutionMode
	}
	if file.BindAddr != "" {
		cfg.BindAddr = file.BindAddr
	}
	if file.RepoBindingsPath != "" {
		cfg.RepoBindingsPath = file.RepoBindingsPath
	}
}

func parseSandboxImages(raw string) (map[string]string, error) {
	var images map[string]string
	if err := json.Unmarshal([]byte(raw), &images); err != nil {
		return nil, err
	}
	if len(images) == 0 {
		return nil, errors.New("至少配置一个适配器镜像")
	}
	return images, nil
}

func (c Config) SandboxImageFor(adapterID string) string {
	if image := strings.TrimSpace(c.SandboxImages[adapterID]); image != "" {
		return image
	}
	if adapterID == c.Adapter {
		return strings.TrimSpace(c.SandboxImage)
	}
	return ""
}

func (c Config) SandboxImageList() []string {
	seen := map[string]bool{}
	images := []string{}
	for id := range c.AdapterSpecs {
		image := strings.TrimSpace(c.SandboxImageFor(id))
		if image != "" && !seen[image] {
			seen[image] = true
			images = append(images, image)
		}
	}
	if len(images) == 0 && strings.TrimSpace(c.SandboxImage) != "" {
		images = append(images, strings.TrimSpace(c.SandboxImage))
	}
	return images
}

func parseAdapterSpecs(raw string) (map[string]AdapterSpec, error) {
	var specs map[string]AdapterSpec
	if err := json.Unmarshal([]byte(raw), &specs); err != nil {
		return nil, err
	}
	if len(specs) == 0 {
		return nil, errors.New("至少配置一个适配器")
	}
	return specs, nil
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
