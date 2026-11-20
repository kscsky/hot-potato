package repository

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func gitCommand(t *testing.T, dir string, args ...string) string {
	t.Helper()
	command := exec.Command("git", append([]string{"-C", dir}, args...)...)
	command.Env = append(os.Environ(), "GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com")
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, output)
	}
	return strings.TrimSpace(string(output))
}

func initRepository(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	dir := t.TempDir()
	gitCommand(t, dir, "init", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("initial\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitCommand(t, dir, "add", "-A")
	gitCommand(t, dir, "commit", "-m", "initial")
	return dir
}

func commitCount(t *testing.T, dir, branch string) string {
	t.Helper()
	return gitCommand(t, dir, "rev-list", "--count", branch)
}

func TestWorktreeRunContinuesSameBranchWithBaseline(t *testing.T) {
	repoPath := initRepository(t)
	baseline := gitCommand(t, repoPath, "rev-parse", "main")
	manager := New(map[string]string{"repo-1": repoPath}, t.TempDir(), "worktree")
	ctx := context.Background()
	claim := Claim{
		ID: "repo-1", Name: "hot-potato", Mode: "worktree",
		BaseBranch: "main", Branch: "hotpotato/abc123",
	}

	first, err := manager.Prepare(ctx, claim, "run-1", "issue-1")
	if err != nil {
		t.Fatalf("prepare first: %v", err)
	}
	if first.Mode() != "worktree" || first.Baseline != baseline {
		t.Fatalf("first workspace = %+v", first)
	}
	if err := os.WriteFile(filepath.Join(first.Path, "first.txt"), []byte("one\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	firstMeta, err := first.Finalize(ctx, "run-1")
	if err != nil {
		t.Fatalf("finalize first: %v", err)
	}
	first.Cleanup(ctx)
	if firstMeta.Baseline != baseline || firstMeta.Head == "" {
		t.Fatalf("first metadata = %+v", firstMeta)
	}
	if !strings.Contains(string(firstMeta.Diff), "first.txt") {
		t.Fatalf("first diff = %s", firstMeta.Diff)
	}

	second, err := manager.Prepare(ctx, claim, "run-2", "issue-1")
	if err != nil {
		t.Fatalf("prepare second: %v", err)
	}
	if second.Path == first.Path {
		t.Fatalf("second run reused worktree path %s", second.Path)
	}
	if second.Baseline != baseline {
		t.Fatalf("second baseline = %q, want %q", second.Baseline, baseline)
	}
	if err := os.WriteFile(filepath.Join(second.Path, "second.txt"), []byte("two\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	secondMeta, err := second.Finalize(ctx, "run-2")
	if err != nil {
		t.Fatalf("finalize second: %v", err)
	}
	second.Cleanup(ctx)
	if secondMeta.Baseline != baseline || secondMeta.Head == firstMeta.Head {
		t.Fatalf("second metadata = %+v", secondMeta)
	}
	diff := string(secondMeta.Diff)
	if !strings.Contains(diff, "first.txt") || !strings.Contains(diff, "second.txt") {
		t.Fatalf("continued diff = %s", diff)
	}
	if count := commitCount(t, repoPath, "hotpotato/abc123"); count != "3" {
		t.Fatalf("branch commits = %s, want 3 (initial + two runs)", count)
	}
}

func TestWorktreesAreIndependentForConcurrentIssues(t *testing.T) {
	repoPath := initRepository(t)
	manager := New(map[string]string{"repo-1": repoPath}, t.TempDir(), "worktree")
	ctx := context.Background()

	first, err := manager.Prepare(ctx, Claim{
		ID: "repo-1", Mode: "worktree", BaseBranch: "main",
		Branch: "hotpotato/issue-a",
	}, "run-a", "issue-a")
	if err != nil {
		t.Fatal(err)
	}
	second, err := manager.Prepare(ctx, Claim{
		ID: "repo-1", Mode: "worktree", BaseBranch: "main",
		Branch: "hotpotato/issue-b",
	}, "run-b", "issue-b")
	if err != nil {
		t.Fatal(err)
	}
	if first.Path == second.Path {
		t.Fatalf("concurrent runs share worktree %s", first.Path)
	}
	if err := os.WriteFile(filepath.Join(first.Path, "a.txt"), []byte("a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(second.Path, "b.txt"), []byte("b\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	firstMeta, err := first.Finalize(ctx, "run-a")
	if err != nil {
		t.Fatal(err)
	}
	secondMeta, err := second.Finalize(ctx, "run-b")
	if err != nil {
		t.Fatal(err)
	}
	first.Cleanup(ctx)
	second.Cleanup(ctx)
	if !strings.Contains(string(firstMeta.Diff), "a.txt") ||
		strings.Contains(string(firstMeta.Diff), "b.txt") {
		t.Fatalf("first diff = %s", firstMeta.Diff)
	}
	if !strings.Contains(string(secondMeta.Diff), "b.txt") ||
		strings.Contains(string(secondMeta.Diff), "a.txt") {
		t.Fatalf("second diff = %s", secondMeta.Diff)
	}
}

func TestPrepareFailures(t *testing.T) {
	repoPath := initRepository(t)
	ctx := context.Background()

	missing := New(map[string]string{}, t.TempDir(), "worktree")
	if _, err := missing.Prepare(ctx, Claim{ID: "repo-1", Mode: "worktree"}, "run", "issue"); !errors.Is(err, ErrMissing) {
		t.Fatalf("missing repo error = %v", err)
	}

	unsupported := New(map[string]string{"repo-1": repoPath}, t.TempDir(), "direct")
	if _, err := unsupported.Prepare(ctx, Claim{ID: "repo-1", Mode: "worktree", BaseBranch: "main"},
		"run", "issue"); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("unsupported worktree error = %v", err)
	}

	noGit := New(map[string]string{"repo-1": repoPath}, t.TempDir(), "worktree")
	noGit.gitPath = ""
	if _, err := noGit.Prepare(ctx, Claim{ID: "repo-1", Mode: "worktree"}, "run", "issue"); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("no git error = %v", err)
	}
}

func TestDirectModeSerializesRuns(t *testing.T) {
	repoPath := initRepository(t)
	manager := New(map[string]string{"repo-1": repoPath}, t.TempDir(), "direct")
	ctx := context.Background()
	claim := Claim{ID: "repo-1", Mode: "direct", BaseBranch: "main", Branch: "hotpotato/direct"}

	first, err := manager.Prepare(ctx, claim, "run-1", "issue-1")
	if err != nil {
		t.Fatal(err)
	}
	if first.Mode() != "direct" || first.Path != repoPath {
		t.Fatalf("direct workspace = %+v", first)
	}
	if first.Baseline == "" {
		t.Fatal("direct baseline is empty")
	}
	if _, err := manager.Prepare(ctx, claim, "run-2", "issue-2"); !errors.Is(err, ErrBusy) {
		t.Fatalf("second direct run error = %v", err)
	}

	if err := os.WriteFile(filepath.Join(repoPath, "direct.txt"), []byte("direct\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	meta, err := first.Finalize(ctx, "run-1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(meta.Diff), "direct.txt") {
		t.Fatalf("direct diff = %s", meta.Diff)
	}
	first.Cleanup(ctx)

	second, err := manager.Prepare(ctx, claim, "run-3", "issue-3")
	if err != nil {
		t.Fatalf("prepare after release: %v", err)
	}
	second.Cleanup(ctx)
}

func TestCommitFailurePreservesWorktree(t *testing.T) {
	repoPath := initRepository(t)
	manager := New(map[string]string{"repo-1": repoPath}, t.TempDir(), "worktree")
	ctx := context.Background()
	workspace, err := manager.Prepare(ctx, Claim{
		ID: "repo-1", Mode: "worktree", BaseBranch: "main",
		Branch: "hotpotato/locked",
	}, "run-locked", "issue-locked")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace.Path, "work.txt"), []byte("work\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	lockPath := gitCommand(t, workspace.Path, "rev-parse", "--git-path", "index.lock")
	if !filepath.IsAbs(lockPath) {
		lockPath = filepath.Join(workspace.Path, lockPath)
	}
	if err := os.WriteFile(lockPath, []byte("locked"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := workspace.Finalize(ctx, "run-locked"); err == nil {
		t.Fatal("finalize should fail while the index is locked")
	}
	if _, err := os.Stat(filepath.Join(workspace.Path, "work.txt")); err != nil {
		t.Fatalf("worktree must be preserved on commit failure: %v", err)
	}
	_ = os.Remove(lockPath)
	workspace.Cleanup(ctx)
	if _, err := os.Stat(workspace.Path); !os.IsNotExist(err) {
		t.Fatalf("worktree still exists after cleanup: %v", err)
	}
}

func TestWorkdirPrepareSkipsGit(t *testing.T) {
	dir := t.TempDir()
	manager := New(map[string]string{"wd-1": dir}, t.TempDir(), "worktree")
	ctx := context.Background()

	workspace, err := manager.Prepare(ctx, Claim{ID: "wd-1", Name: "notes", Kind: "workdir"}, "run-1", "issue-1")
	if err != nil {
		t.Fatalf("prepare workdir: %v", err)
	}
	if workspace.Mode() != "workdir" {
		t.Fatalf("workspace mode = %s, want workdir", workspace.Mode())
	}

	meta, err := workspace.Finalize(ctx, "run-1")
	if err != nil {
		t.Fatalf("finalize workdir: %v", err)
	}
	if meta.Diff != nil || meta.Head != "" || meta.Branch != "" || meta.Baseline != "" {
		t.Fatalf("workdir metadata = %+v", meta)
	}
	workspace.Cleanup(ctx)

	// 不存在的目录应报 ErrMissing，且不阻塞其他 workdir。
	manager.Bind("wd-2", filepath.Join(dir, "missing"))
	if _, err := manager.Prepare(ctx, Claim{ID: "wd-2", Kind: "workdir"}, "run-3", "issue-1"); !errors.Is(err, ErrMissing) {
		t.Fatalf("missing dir err = %v", err)
	}
}

func TestWorkdirSerializesRuns(t *testing.T) {
	dir := t.TempDir()
	manager := New(map[string]string{"wd-1": dir}, t.TempDir(), "worktree")
	ctx := context.Background()
	claim := Claim{ID: "wd-1", Name: "notes", Kind: "workdir"}

	first, err := manager.Prepare(ctx, claim, "run-1", "issue-1")
	if err != nil {
		t.Fatalf("prepare first workdir: %v", err)
	}
	if _, err := manager.Prepare(ctx, claim, "run-2", "issue-2"); !errors.Is(err, ErrBusy) {
		t.Fatalf("second workdir run error = %v, want ErrBusy", err)
	}
	first.Cleanup(ctx)

	second, err := manager.Prepare(ctx, claim, "run-3", "issue-3")
	if err != nil {
		t.Fatalf("prepare after release: %v", err)
	}
	second.Cleanup(ctx)
}
