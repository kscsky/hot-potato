package sandbox

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"hotpotato/daemon/internal/process"
)

const (
	ModeNone      = "none"
	ModeContainer = "container"
)

type Settings struct {
	Runtime      string
	Image        string
	Network      string
	Memory       string
	CPUs         string
	PIDs         string
	ContainerCLI string
	InstanceID   string
}

type Launcher struct {
	Settings Settings
	// Exec is injectable so tests can fake the container runtime.
	Exec func(ctx context.Context, name string, args ...string) ([]byte, error)
}

func New(settings Settings) *Launcher {
	if settings.Runtime == "" {
		settings.Runtime = "docker"
	}
	if settings.Network == "" {
		settings.Network = "bridge"
	}
	if settings.Memory == "" {
		settings.Memory = "2g"
	}
	if settings.CPUs == "" {
		settings.CPUs = "2"
	}
	if settings.PIDs == "" {
		settings.PIDs = "512"
	}
	if settings.ContainerCLI == "" {
		settings.ContainerCLI = "claude"
	}
	return &Launcher{Settings: settings, Exec: runCommand}
}

func runCommand(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).CombinedOutput()
}

func ResolveRuntime(runtimeName string) (string, error) {
	name := strings.TrimSpace(runtimeName)
	if name == "" {
		name = "docker"
	}
	path, err := exec.LookPath(name)
	if err != nil {
		return "", fmt.Errorf("沙箱运行时 %s 不可用: %w", name, err)
	}
	return path, nil
}

func (l *Launcher) Validate(ctx context.Context) error {
	return l.ValidateImages(ctx, []string{l.Settings.Image})
}

func (l *Launcher) ValidateImages(ctx context.Context, images []string) error {
	if _, err := ResolveRuntime(l.Settings.Runtime); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, image := range images {
		image = strings.TrimSpace(image)
		if image == "" {
			return fmt.Errorf("sandbox=container 时必须为每个适配器配置镜像")
		}
		if seen[image] {
			continue
		}
		seen[image] = true
		output, err := l.Exec(ctx, l.Settings.Runtime, "image", "inspect", image)
		_ = output
		if err != nil {
			return fmt.Errorf("无法找到沙箱镜像 %s: %w", image, err)
		}
	}
	return nil
}

func ContainerName(runID string) string {
	return "hp-run-" + sanitize(runID)
}

func sanitize(value string) string {
	var builder strings.Builder
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			builder.WriteRune(r)
		} else if r >= 'A' && r <= 'Z' {
			builder.WriteRune(r + ('a' - 'A'))
		} else {
			builder.WriteRune('-')
		}
	}
	return builder.String()
}

// Command builds the host-side docker/podman client command. Adapter args
// include the prompt; the adapter still owns stdout/stderr handling.
func (l *Launcher) Command(
	runID, workspaceID, workDir, hostExecutable string,
	adapterArgs []string,
) (*exec.Cmd, error) {
	return l.CommandWithImage(
		runID, workspaceID, workDir, l.Settings.Image, hostExecutable, adapterArgs,
	)
}

func (l *Launcher) CommandWithImage(
	runID, workspaceID, workDir, image, hostExecutable string,
	adapterArgs []string,
) (*exec.Cmd, error) {
	return l.CommandFor(
		runID, workspaceID, workDir, image, l.Settings.ContainerCLI,
		hostExecutable, adapterArgs,
	)
}

func (l *Launcher) CommandFor(
	runID, workspaceID, workDir, image, containerCLI, hostExecutable string,
	adapterArgs []string,
) (*exec.Cmd, error) {
	args := l.ArgsWithImageCLI(runID, workspaceID, workDir, image, containerCLI)
	args = append(args, adapterArgs...)
	cmd := exec.Command(hostExecutable, args...)
	cmd.Dir = workDir
	cmd.Env = process.SafeEnv()
	process.Configure(cmd)
	return cmd, nil
}

func (l *Launcher) Args(runID, workspaceID, workDir string) []string {
	return l.ArgsWithImage(runID, workspaceID, workDir, l.Settings.Image)
}

func (l *Launcher) ArgsWithImage(runID, workspaceID, workDir, image string) []string {
	return l.ArgsWithImageCLI(
		runID, workspaceID, workDir, image, l.Settings.ContainerCLI,
	)
}

func (l *Launcher) ArgsWithImageCLI(
	runID, workspaceID, workDir, image, containerCLI string,
) []string {
	args := []string{
		"run", "--rm", "-i",
		"--name", ContainerName(runID),
		"--label", "hotpotato.run_id=" + runID,
		"--label", "hotpotato.workspace_id=" + workspaceID,
		"--label", "hotpotato.instance=" + l.Settings.InstanceID,
		"--read-only",
		"--tmpfs", "/tmp:rw,noexec,nosuid,size=256m",
		"--user", "1000:1000",
		"--cap-drop=ALL",
		"--security-opt=no-new-privileges",
		"--pids-limit", l.Settings.PIDs,
		"--memory", l.Settings.Memory,
		"--cpus", l.Settings.CPUs,
		"--network", l.Settings.Network,
		"-v", filepath.ToSlash(workDir) + ":/workspace:rw",
		"-w", "/workspace",
	}
	for _, entry := range process.SafeEnv() {
		key, _, found := strings.Cut(entry, "=")
		if !found || !sandboxEnvAllowed(key) {
			continue
		}
		// Passing only the key lets the runtime read the value from the
		// docker client environment without putting secrets in argv.
		args = append(args, "-e", key)
	}
	args = append(args, image, containerCLI)
	return args
}

func sandboxEnvAllowed(key string) bool {
	upper := strings.ToUpper(key)
	return strings.HasPrefix(upper, "ANTHROPIC_") ||
		strings.HasPrefix(upper, "OPENAI_") ||
		strings.HasPrefix(upper, "CLAUDE_CODE_")
}

func (l *Launcher) Cleanup(ctx context.Context, runID string) error {
	name := ContainerName(runID)
	timeoutCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	_, _ = l.Exec(timeoutCtx, l.Settings.Runtime, "stop", "--time=10", name)
	_, _ = l.Exec(timeoutCtx, l.Settings.Runtime, "kill", name)
	_, err := l.Exec(timeoutCtx, l.Settings.Runtime, "rm", "-f", name)
	return err
}

// CleanupOrphans removes containers left by a previous process of this daemon
// instance. It only matches the instance label, so other daemons are untouched.
func (l *Launcher) CleanupOrphans(ctx context.Context) error {
	if strings.TrimSpace(l.Settings.InstanceID) == "" {
		return nil
	}
	output, err := l.Exec(ctx, l.Settings.Runtime, "ps", "-aq",
		"--filter", "label=hotpotato.instance="+l.Settings.InstanceID)
	if err != nil {
		return err
	}
	ids := strings.Fields(strings.TrimSpace(string(output)))
	if len(ids) == 0 {
		return nil
	}
	_, err = l.Exec(ctx, l.Settings.Runtime, append([]string{"rm", "-f"}, ids...)...)
	return err
}
