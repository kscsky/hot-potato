package bind

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"hotpotato/daemon/internal/client"
	"hotpotato/daemon/internal/repository"
)

// gitRepo 在临时目录里造一个最小 git 仓库（环境没有 git 时跳过）。
func gitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Skipf("git 不可用: %v: %s", err, out)
		}
	}
	runGit("init", "-b", "main")
	runGit("-c", "user.email=t@t", "-c", "user.name=t", "commit", "--allow-empty", "-m", "init")
	return dir
}

func newTestServer(t *testing.T, repos *repository.Manager, store *Store) *httptest.Server {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	server := NewServer(repos, store, client.New("http://127.0.0.1:1", "none"), t.TempDir(), logger)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/browse", server.handleBrowse)
	mux.HandleFunc("POST /api/bind", server.handleBind)
	mux.HandleFunc("POST /api/unbind", server.handleUnbind)
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return ts
}

func TestBindDecodeAndValidation(t *testing.T) {
	repoDir := gitRepo(t)
	store := NewStore(filepath.Join(t.TempDir(), "bindings.json"))
	repos := repository.New(nil, t.TempDir(), "worktree")
	ts := newTestServer(t, repos, store)

	res, err := http.Post(ts.URL+"/api/bind", "application/json",
		strings.NewReader(`{"repository_id":"r1","path":"y"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	// path=y 不是绝对路径，应被 400 拦住而不是 JSON 解析失败。
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d", res.StatusCode)
	}
	var body map[string]string
	_ = json.NewDecoder(res.Body).Decode(&body)
	if body["error"] == "请发送合法的 JSON 对象" {
		t.Fatal("valid JSON must not fail decode")
	}

	rawPath, _ := json.Marshal(repoDir)
	payload := `{"repository_id":"r1","path":` + string(rawPath) + `}`
	res2, err := http.Post(ts.URL+"/api/bind", "application/json",
		strings.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	defer res2.Body.Close()
	var body2 map[string]any
	_ = json.NewDecoder(res2.Body).Decode(&body2)
	if res2.StatusCode != http.StatusOK {
		t.Fatalf("bind status = %d, body = %v", res2.StatusCode, body2)
	}
	if repos.Snapshot()["r1"] != filepath.Clean(repoDir) {
		t.Fatalf("snapshot = %v", repos.Snapshot())
	}
	stored, err := store.Load()
	if err != nil || stored["r1"] != filepath.Clean(repoDir) {
		t.Fatalf("stored = %v, err = %v", stored, err)
	}

	res3, err := http.Post(ts.URL+"/api/unbind", "application/json",
		strings.NewReader(`{"repository_id":"r1"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer res3.Body.Close()
	if res3.StatusCode != http.StatusOK {
		t.Fatalf("unbind status = %d", res3.StatusCode)
	}
	if _, ok := repos.Snapshot()["r1"]; ok {
		t.Fatal("unbind must remove the mapping")
	}
}

func TestBrowseAndScan(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "proj")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	entries, err := Browse(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || !entries[0].IsGit {
		t.Fatalf("entries = %+v", entries)
	}
	found := ScanRepos(context.Background(), []string{root})
	seen := false
	for _, item := range found {
		if item.Path == repo {
			seen = true
		}
	}
	if !seen {
		t.Fatalf("scan did not find %s: %+v", repo, found)
	}
}
