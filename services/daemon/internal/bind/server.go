package bind

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"hotpotato/daemon/internal/client"
	"hotpotato/daemon/internal/repository"
)

// Server 是 daemon 在本机提供的仓库绑定服务：页面 + 本地 API。
// 只监听回环地址；绑定关系写入 Store 并同步进 repository.Manager，
// 随后由常规心跳上报给服务端。
type Server struct {
	repos    *repository.Manager
	store    *Store
	api      *client.Client
	logger   *slog.Logger
	workRoot string
}

func NewServer(
	repos *repository.Manager, store *Store, api *client.Client,
	workRoot string, logger *slog.Logger,
) *Server {
	return &Server{
		repos: repos, store: store, api: api,
		workRoot: workRoot, logger: logger,
	}
}

// Run 启动监听并阻塞到 ctx 结束；地址不可用时返回错误（由调用方决定是否退出）。
func (s *Server) Run(ctx context.Context, addr string) error {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.handlePage)
	mux.HandleFunc("GET /api/state", s.handleState)
	mux.HandleFunc("GET /api/scan", s.handleScan)
	mux.HandleFunc("GET /api/browse", s.handleBrowse)
	mux.HandleFunc("POST /api/bind", s.handleBind)
	mux.HandleFunc("POST /api/unbind", s.handleUnbind)

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	httpServer := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shutdownCtx)
	}()
	err = httpServer.Serve(listener)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

type boundRepo struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Kind          string   `json:"kind"`
	Mode          string   `json:"mode"`
	DefaultBranch string   `json:"default_branch"`
	Path          string   `json:"path"`
	Git           RepoInfo `json:"git"`
}

type pendingRepo struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Kind          string `json:"kind"`
	Mode          string `json:"mode"`
	DefaultBranch string `json:"default_branch"`
	CreatedAt     string `json:"created_at"`
}

type stateResponse struct {
	Bound       []boundRepo   `json:"bound"`
	Pending     []pendingRepo `json:"pending"`
	ServerError string        `json:"server_error,omitempty"`
}

func (s *Server) serverRepos(ctx context.Context) ([]client.RepositoryRef, string) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	repos, err := s.api.ListRepositories(ctx)
	if err != nil {
		return nil, err.Error()
	}
	return repos, ""
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	refs, serverErr := s.serverRepos(r.Context())
	nameByID := map[string]client.RepositoryRef{}
	for _, ref := range refs {
		nameByID[ref.ID] = ref
	}
	mapping := s.repos.Snapshot()
	bound := []boundRepo{}
	for id, path := range mapping {
		entry := boundRepo{ID: id, Path: path}
		if ref, ok := nameByID[id]; ok {
			entry.Name = ref.Name
			entry.Kind = ref.Kind
			entry.Mode = ref.Mode
			entry.DefaultBranch = ref.DefaultBranch
		} else {
			entry.Name = id
		}
		if IsGitRepo(r.Context(), path) {
			entry.Git = InspectRepo(r.Context(), path)
		}
		bound = append(bound, entry)
	}
	sort.Slice(bound, func(i, j int) bool { return bound[i].Name < bound[j].Name })

	pending := []pendingRepo{}
	for _, ref := range refs {
		if _, ok := mapping[ref.ID]; ok {
			continue
		}
		pending = append(pending, pendingRepo{
			ID: ref.ID, Name: ref.Name, Kind: ref.Kind, Mode: ref.Mode,
			DefaultBranch: ref.DefaultBranch, CreatedAt: ref.CreatedAt,
		})
	}
	writeJSON(w, http.StatusOK, stateResponse{
		Bound: bound, Pending: pending, ServerError: serverErr,
	})
}

func (s *Server) handleScan(w http.ResponseWriter, r *http.Request) {
	extra := []string{filepath.Dir(s.workRoot)}
	for _, path := range s.repos.Snapshot() {
		extra = append(extra, filepath.Dir(path))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"repos": ScanRepos(r.Context(), extra),
	})
}

func (s *Server) handleBrowse(w http.ResponseWriter, r *http.Request) {
	dir := strings.TrimSpace(r.URL.Query().Get("dir"))
	if dir == "" {
		// 顶层：给出浏览起点（home 与各盘符）。
		roots := []DirEntry{}
		for _, root := range scanRoots(nil) {
			roots = append(roots, DirEntry{
				Name: root, Path: root, IsGit: hasGitDir(root),
			})
		}
		writeJSON(w, http.StatusOK, map[string]any{"dir": "", "entries": roots})
		return
	}
	if !filepath.IsAbs(dir) {
		writeError(w, http.StatusBadRequest, "dir 必须是绝对路径")
		return
	}
	entries, err := Browse(dir)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无法读取目录: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"dir":     dir,
		"entries": entries,
		"is_git":  hasGitDir(dir),
	})
}

type bindRequest struct {
	RepositoryID string `json:"repository_id"`
	Path         string `json:"path"`
	Kind         string `json:"kind"`
	GitInit      bool   `json:"git_init"`
}

func (s *Server) handleBind(w http.ResponseWriter, r *http.Request) {
	if !s.sameOrigin(r) {
		writeError(w, http.StatusForbidden, "只允许本机页面操作")
		return
	}
	var req bindRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请发送合法的 JSON 对象")
		return
	}
	repoID := strings.TrimSpace(req.RepositoryID)
	path := strings.TrimSpace(req.Path)
	if repoID == "" || path == "" {
		writeError(w, http.StatusBadRequest, "repository_id 与 path 都不能为空")
		return
	}
	if !filepath.IsAbs(path) {
		writeError(w, http.StatusBadRequest, "path 必须是绝对路径")
		return
	}
	path = filepath.Clean(path)

	refs, serverErr := s.serverRepos(r.Context())
	known := serverErr != ""
	refKind := ""
	for _, ref := range refs {
		if ref.ID == repoID {
			known = true
			refKind = ref.Kind
			break
		}
	}
	if !known {
		writeError(w, http.StatusNotFound, "服务端没有这个仓库，请先在 web 端登记")
		return
	}

	kind := strings.TrimSpace(req.Kind)
	if kind == "" {
		kind = refKind
		if kind == "" {
			kind = "git"
		}
	}
	if kind != "git" && kind != "workdir" {
		writeError(w, http.StatusBadRequest, "kind 只能是 git 或 workdir")
		return
	}

	if kind == "workdir" {
		info, err := os.Stat(path)
		if err != nil || !info.IsDir() {
			writeError(w, http.StatusBadRequest, "这个目录不存在或不可读")
			return
		}
	} else if !IsGitRepo(r.Context(), path) {
		if !req.GitInit {
			writeError(w, http.StatusBadRequest, "这个目录不是 git 仓库；请选择「初始化 git」或改为工作目录")
			return
		}
		if err := InitGitRepo(r.Context(), path); err != nil {
			writeError(w, http.StatusInternalServerError, "git init 失败: "+err.Error())
			return
		}
	}

	if refKind != "" && refKind != kind {
		if err := s.api.SetRepositoryKind(r.Context(), repoID, kind); err != nil {
			writeError(w, http.StatusBadGateway, "同步位置类型失败: "+err.Error())
			return
		}
	}

	s.repos.Bind(repoID, path)
	if err := s.store.Save(s.repos.Snapshot()); err != nil {
		s.repos.Unbind(repoID)
		writeError(w, http.StatusInternalServerError, "保存绑定失败: "+err.Error())
		return
	}
	s.logger.Info("仓库已绑定本地路径", "repository", repoID, "path", path)
	writeJSON(w, http.StatusOK, map[string]any{
		"bound": true, "repository_id": repoID, "path": path,
	})
}

func (s *Server) handleUnbind(w http.ResponseWriter, r *http.Request) {
	if !s.sameOrigin(r) {
		writeError(w, http.StatusForbidden, "只允许本机页面操作")
		return
	}
	var req bindRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "请发送合法的 JSON 对象")
		return
	}
	repoID := strings.TrimSpace(req.RepositoryID)
	if repoID == "" {
		writeError(w, http.StatusBadRequest, "repository_id 不能为空")
		return
	}
	s.repos.Unbind(repoID)
	if err := s.store.Save(s.repos.Snapshot()); err != nil {
		writeError(w, http.StatusInternalServerError, "保存绑定失败: "+err.Error())
		return
	}
	s.logger.Info("仓库已解绑", "repository", repoID)
	writeJSON(w, http.StatusOK, map[string]any{"bound": false, "repository_id": repoID})
}

// sameOrigin 挡住从别的网页发起的跨站请求：绑定页只监听回环地址，
// 但浏览器仍可能从任意站点向 127.0.0.1 发 POST（DNS rebinding / CSRF）。
// 同源页面 fetch 会带 Origin；没有 Origin 的（curl、同源导航）直接放行。
func (s *Server) sameOrigin(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	return strings.HasPrefix(origin, "http://127.0.0.1:") ||
		strings.HasPrefix(origin, "http://localhost:") ||
		strings.HasPrefix(origin, "http://[::1]:")
}

func (s *Server) handlePage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(pageHTML))
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
