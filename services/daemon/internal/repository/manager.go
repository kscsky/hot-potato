package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

var (
	ErrMissing     = errors.New("repository_missing")
	ErrBusy        = errors.New("repository_busy")
	ErrUnsupported = errors.New("repository_unsupported")
)

type Claim struct {
	ID         string
	Name       string
	Kind       string
	Mode       string
	BaseBranch string
	Branch     string
	Baseline   string
}

type Manager struct {
	WorktreeRoot  string
	ExecutionMode string
	gitPath       string

	mu      sync.Mutex
	locks   map[string]*sync.Mutex
	repoMap map[string]string
}

type Workspace struct {
	Path     string
	RepoPath string
	Branch   string
	Baseline string
	mode     string
	gitPath  string
	worktree bool
	release  func()
}

type Metadata struct {
	Branch   string
	Baseline string
	Head     string
	Diff     []byte
}

func New(repoMap map[string]string, worktreeRoot, executionMode string) *Manager {
	if strings.TrimSpace(worktreeRoot) == "" {
		worktreeRoot = filepath.Join(os.TempDir(), "hotpotato-worktrees")
	}
	if executionMode != "direct" {
		executionMode = "worktree"
	}
	gitPath, _ := exec.LookPath("git")
	initial := map[string]string{}
	for id, path := range repoMap {
		initial[id] = path
	}
	return &Manager{
		repoMap: initial, WorktreeRoot: worktreeRoot,
		ExecutionMode: executionMode, gitPath: gitPath,
		locks: map[string]*sync.Mutex{},
	}
}

// Bind points a repository ID at a local path; Unbind removes it. Snapshot
// returns a copy of the current mapping for heartbeat reporting.
func (m *Manager) Bind(repositoryID, path string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.repoMap[repositoryID] = path
}

func (m *Manager) Unbind(repositoryID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.repoMap, repositoryID)
}

func (m *Manager) Snapshot() map[string]string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]string, len(m.repoMap))
	for id, path := range m.repoMap {
		out[id] = path
	}
	return out
}

func (m *Manager) pathFor(repositoryID string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.repoMap[repositoryID]
}

func LoadMap(raw string) (map[string]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return map[string]string{}, nil
	}
	if !strings.HasPrefix(raw, "{") {
		data, err := os.ReadFile(raw)
		if err != nil {
			return nil, fmt.Errorf("读取 repo-map 失败: %w", err)
		}
		raw = string(data)
	}
	mapping := map[string]string{}
	if err := json.Unmarshal([]byte(raw), &mapping); err != nil {
		return nil, fmt.Errorf("repo-map 必须是 JSON 对象或 JSON 文件: %w", err)
	}
	return mapping, nil
}

func (m *Manager) Capabilities() map[string]bool {
	return map[string]bool{
		"git":      m.gitPath != "",
		"worktree": m.gitPath != "" && m.ExecutionMode == "worktree",
	}
}

func (m *Manager) Prepare(
	ctx context.Context, claim Claim, runID, issueID string,
) (*Workspace, error) {
	repoPath := strings.TrimSpace(m.pathFor(claim.ID))
	if repoPath == "" {
		return nil, ErrMissing
	}
	if claim.Kind == "workdir" {
		return m.prepareWorkdir(ctx, claim, repoPath)
	}
	if m.gitPath == "" {
		return nil, ErrUnsupported
	}
	repoPath, err := filepath.Abs(repoPath)
	if err != nil {
		return nil, ErrMissing
	}
	if err := m.requireGitRepo(ctx, repoPath); err != nil {
		return nil, ErrMissing
	}
	if claim.Mode == "worktree" && m.ExecutionMode != "worktree" {
		return nil, ErrUnsupported
	}
	if claim.Mode == "direct" {
		return m.prepareDirect(ctx, claim, repoPath)
	}
	return m.prepareWorktree(ctx, claim, repoPath, runID, issueID)
}

func (m *Manager) prepareWorkdir(ctx context.Context, claim Claim, repoPath string) (*Workspace, error) {
	repoPath, err := filepath.Abs(repoPath)
	if err != nil {
		return nil, ErrMissing
	}
	info, err := os.Stat(repoPath)
	if err != nil || !info.IsDir() {
		return nil, ErrMissing
	}
	lock := m.lockFor(repoPath)
	if !lock.TryLock() {
		return nil, ErrBusy
	}
	return &Workspace{
		Path: repoPath, RepoPath: repoPath, Branch: "", Baseline: "",
		mode: "workdir", gitPath: "",
		release: lock.Unlock,
	}, nil
}

func (m *Manager) prepareDirect(ctx context.Context, claim Claim, repoPath string) (*Workspace, error) {
	lock := m.lockFor(repoPath)
	if !lock.TryLock() {
		return nil, ErrBusy
	}
	baseline := strings.TrimSpace(claim.Baseline)
	if baseline == "" {
		output, _ := m.git(ctx, repoPath, "rev-parse", claim.BaseBranch)
		baseline = strings.TrimSpace(output)
	}
	return &Workspace{
		Path: repoPath, RepoPath: repoPath, Branch: claim.Branch,
		Baseline: baseline, mode: "direct", gitPath: m.gitPath,
		release: lock.Unlock,
	}, nil
}

func (m *Manager) prepareWorktree(
	ctx context.Context, claim Claim, repoPath, runID, issueID string,
) (*Workspace, error) {
	if err := os.MkdirAll(m.WorktreeRoot, 0o700); err != nil {
		return nil, err
	}
	shortIssue := shortID(issueID)
	shortRun := shortID(runID)
	worktreePath := filepath.Join(m.WorktreeRoot, shortIssue+"-"+shortRun)

	branch := strings.TrimSpace(claim.Branch)
	if branch == "" {
		branch = "hotpotato/" + shortIssue
	}
	baseline := strings.TrimSpace(claim.Baseline)
	baseBranch := strings.TrimSpace(claim.BaseBranch)
	if baseBranch == "" {
		baseBranch = "main"
	}
	branchExists := m.refExists(ctx, repoPath, "refs/heads/"+branch)
	if branchExists {
		if _, err := m.git(ctx, repoPath, "worktree", "add", worktreePath, branch); err != nil {
			return nil, err
		}
		if baseline == "" {
			output, _ := m.git(ctx, worktreePath, "merge-base", branch, baseBranch)
			baseline = strings.TrimSpace(output)
		}
	} else {
		if baseline == "" {
			output, _ := m.git(ctx, repoPath, "rev-parse", baseBranch)
			baseline = strings.TrimSpace(output)
		}
		if _, err := m.git(ctx, repoPath, "worktree", "add", "-b", branch, worktreePath, baseBranch); err != nil {
			return nil, err
		}
	}
	return &Workspace{
		Path: worktreePath, RepoPath: repoPath, Branch: branch,
		Baseline: baseline, mode: "worktree", gitPath: m.gitPath,
		worktree: true,
	}, nil
}

func (w *Workspace) Mode() string { return w.mode }

func (w *Workspace) Finalize(ctx context.Context, runID string) (Metadata, error) {
	meta := Metadata{Branch: w.Branch, Baseline: w.Baseline}
	if w.mode == "workdir" {
		// 工作目录不做版本管理，没有分支、基线和 diff。
		return meta, nil
	}
	if w.mode == "worktree" {
		for _, name := range []string{
			"ISSUE.md", "PREVIOUS_HANDOFF.json", "HANDOFF.json", "SKILLS.md",
		} {
			_ = os.Remove(filepath.Join(w.Path, name))
		}
		if matches, err := filepath.Glob(filepath.Join(w.Path, ".hotpotato-prompt-*")); err == nil {
			for _, path := range matches {
				_ = os.Remove(path)
			}
		}
		if _, err := runGit(ctx, w.gitPath, w.Path, "add", "-A"); err != nil {
			return meta, err
		}
		status, err := runGit(ctx, w.gitPath, w.Path, "status", "--porcelain")
		if err != nil {
			return meta, err
		}
		if strings.TrimSpace(status) != "" {
			if _, err := runGit(ctx, w.gitPath, w.Path,
				"-c", "user.name=Hot Potato",
				"-c", "user.email=hotpotato@localhost",
				"commit", "-m", "hotpotato: run "+runID); err != nil {
				return meta, fmt.Errorf("提交失败，worktree 保留在 %s: %w", w.Path, err)
			}
		}
		head, err := runGit(ctx, w.gitPath, w.Path, "rev-parse", "HEAD")
		if err != nil {
			return meta, err
		}
		meta.Head = strings.TrimSpace(head)
		diff, err := runGit(ctx, w.gitPath, w.Path,
			"diff", w.Baseline+".."+meta.Head)
		if err != nil {
			return meta, err
		}
		meta.Diff = []byte(diff)
		return meta, nil
	}

	diff, err := w.directDiff(ctx)
	if err != nil {
		return meta, err
	}
	meta.Diff = diff
	return meta, nil
}

// directDiff snapshots the working tree into a throwaway index so new files
// appear in the diff without touching the user's real index or commits.
func (w *Workspace) directDiff(ctx context.Context) ([]byte, error) {
	indexFile, err := os.CreateTemp("", "hotpotato-index-")
	if err != nil {
		return nil, err
	}
	indexPath := indexFile.Name()
	_ = indexFile.Close()
	_ = os.Remove(indexPath)
	defer func() { _ = os.Remove(indexPath) }()

	base := strings.TrimSpace(w.Baseline)
	if base == "" {
		base = "HEAD"
	}
	env := []string{"GIT_INDEX_FILE=" + indexPath}
	if _, err := runGitEnv(ctx, w.gitPath, w.Path, env, "read-tree", base); err != nil {
		return nil, err
	}
	if _, err := runGitEnv(ctx, w.gitPath, w.Path, env, "add", "-A"); err != nil {
		return nil, err
	}
	diff, err := runGitEnv(ctx, w.gitPath, w.Path, env, "diff", base)
	if err != nil {
		return nil, err
	}
	return []byte(diff), nil
}

func (w *Workspace) Cleanup(ctx context.Context) {
	if w.worktree {
		_, _ = runGit(ctx, w.gitPath, w.RepoPath, "worktree", "remove", "--force", w.Path)
		_, _ = runGit(ctx, w.gitPath, w.RepoPath, "worktree", "prune")
	}
	if w.release != nil {
		w.release()
	}
}

func (m *Manager) lockFor(repoPath string) *sync.Mutex {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.locks[repoPath] == nil {
		m.locks[repoPath] = &sync.Mutex{}
	}
	return m.locks[repoPath]
}

func (m *Manager) requireGitRepo(ctx context.Context, repoPath string) error {
	output, err := m.git(ctx, repoPath, "rev-parse", "--is-inside-work-tree")
	if err != nil || strings.TrimSpace(output) != "true" {
		return ErrMissing
	}
	if _, err := m.git(ctx, repoPath, "rev-parse", "--verify", "HEAD"); err != nil {
		return ErrMissing
	}
	return nil
}

func (m *Manager) refExists(ctx context.Context, repoPath, ref string) bool {
	_, err := m.git(ctx, repoPath, "show-ref", "--verify", "--quiet", ref)
	return err == nil
}

func (m *Manager) git(ctx context.Context, dir string, args ...string) (string, error) {
	return runGit(ctx, m.gitPath, dir, args...)
}

func runGit(ctx context.Context, gitPath, dir string, args ...string) (string, error) {
	return runGitEnv(ctx, gitPath, dir, nil, args...)
}

func runGitEnv(ctx context.Context, gitPath, dir string, env []string, args ...string) (string, error) {
	command := exec.CommandContext(ctx, gitPath, append([]string{"-C", dir}, args...)...)
	if len(env) > 0 {
		command.Env = append(os.Environ(), env...)
	}
	output, err := command.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(output)))
	}
	return string(output), nil
}

func shortID(id string) string {
	clean := strings.ReplaceAll(id, "-", "")
	if len(clean) > 12 {
		return clean[:12]
	}
	return clean
}
