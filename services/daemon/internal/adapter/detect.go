package adapter

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

type DetectedCLI struct {
	ID      string
	CLI     string
	Args    []string
	Version string
}

var autoCandidates = []struct {
	ID   string
	CLI  string
	Args []string
}{
	{
		ID: "claude", CLI: "claude",
		Args: []string{"-p", "--output-format", "stream-json", "--verbose"},
	},
	{
		ID: "codex", CLI: "codex",
		Args: []string{"exec", "--json", "--skip-git-repo-check"},
	},
	{
		ID: "gemini", CLI: "gemini",
		Args: []string{"--output-format", "json", "-p"},
	},
	{
		ID: "deepseek", CLI: "dsh",
		Args: []string{"--profile", "headless"},
	},
	{
		ID: "pi", CLI: "pi",
		Args: []string{"-p", "--mode", "json", "--no-session"},
	},
}

func ProbeVersion(ctx context.Context, cli string) (string, error) {
	path, err := exec.LookPath(cli)
	if err != nil {
		return "", err
	}
	probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(probeCtx, path, "--version").CombinedOutput()
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(output), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			if len(line) > 120 {
				line = line[:120]
			}
			return line, nil
		}
	}
	return "", exec.ErrNotFound
}

func DetectAutoAdapters(ctx context.Context) []DetectedCLI {
	detected := make([]DetectedCLI, 0, len(autoCandidates))
	for _, candidate := range autoCandidates {
		path, err := exec.LookPath(candidate.CLI)
		if err != nil {
			continue
		}
		version, err := ProbeVersion(ctx, candidate.CLI)
		if err != nil {
			continue
		}
		detected = append(detected, DetectedCLI{
			ID: candidate.ID, CLI: path, Args: candidate.Args, Version: version,
		})
	}
	return detected
}
