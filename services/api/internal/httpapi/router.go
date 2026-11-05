package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/config"
	"hotpotato/api/internal/observability"
	"hotpotato/api/internal/ratelimit"
	"hotpotato/api/internal/realtime"
	"hotpotato/api/internal/service"
	"hotpotato/api/internal/store"
)

type Pinger interface {
	Ping(ctx context.Context) error
}

type Dependencies struct {
	DB          Pinger
	Store       *store.Store
	Hub         *realtime.Hub
	Auth        *service.Auth
	Accounts    *service.Accounts
	Invitations *service.Invitations
	Workspaces  *service.Workspaces
	Agents      *service.Agents
	Issues      *service.Issues
	Runtimes    *service.Runtimes
	Execution   *service.Execution
	Metrics     *observability.Metrics
	Reporter    observability.Reporter
}

type Server struct {
	cfg          config.Config
	db           Pinger
	store        *store.Store
	hub          *realtime.Hub
	logger       *slog.Logger
	auth         *service.Auth
	accounts     *service.Accounts
	invitations  *service.Invitations
	workspaces   *service.Workspaces
	agents       *service.Agents
	issues       *service.Issues
	runtimes     *service.Runtimes
	execution    *service.Execution
	metrics      *observability.Metrics
	reporter     observability.Reporter
	startedAt    time.Time
	authLimiter  *ratelimit.Limiter
	writeLimiter *ratelimit.Limiter
}

func New(cfg config.Config, deps Dependencies, logger *slog.Logger) *Server {
	return &Server{
		cfg:          cfg,
		db:           deps.DB,
		store:        deps.Store,
		hub:          deps.Hub,
		logger:       logger,
		auth:         deps.Auth,
		accounts:     deps.Accounts,
		invitations:  deps.Invitations,
		workspaces:   deps.Workspaces,
		agents:       deps.Agents,
		issues:       deps.Issues,
		runtimes:     deps.Runtimes,
		execution:    deps.Execution,
		metrics:      deps.Metrics,
		reporter:     deps.Reporter,
		startedAt:    time.Now().UTC(),
		authLimiter:  ratelimit.New(20, time.Minute),
		writeLimiter: ratelimit.New(60, time.Minute),
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /readyz", s.handleReady)
	mux.HandleFunc("GET /statusz", s.handleStatus)
	mux.HandleFunc("GET /api/public-config", s.handlePublicConfig)

	if s.auth != nil && s.workspaces != nil {
		mux.Handle("POST /api/auth/register", s.notInDemo(http.HandlerFunc(s.handleRegister)))
		mux.HandleFunc("POST /api/auth/login", s.handleLogin)
		mux.Handle("POST /api/auth/logout", s.requireUser(http.HandlerFunc(s.handleLogout)))
		mux.Handle("GET /api/me", s.requireUser(http.HandlerFunc(s.handleMe)))

		mux.Handle("GET /api/workspaces", s.requireUser(http.HandlerFunc(s.handleListWorkspaces)))
		mux.Handle("POST /api/workspaces", s.requireUser(
			s.notInDemo(http.HandlerFunc(s.handleCreateWorkspace)),
		))
		mux.Handle("GET /api/workspaces/{ws}", s.requireUser(
			s.requireWorkspace(http.HandlerFunc(s.handleGetWorkspace)),
		))
		mux.Handle("GET /api/workspaces/{ws}/members", s.requireUser(
			s.requireWorkspace(http.HandlerFunc(s.handleMembers)),
		))
	}

	if s.auth != nil && s.accounts != nil {
		mux.HandleFunc("POST /api/auth/verify-email", s.handleVerifyEmail)
		mux.HandleFunc("POST /api/auth/password/forgot", s.handleForgotPassword)
		mux.HandleFunc("POST /api/auth/password/reset", s.handleResetPassword)
		mux.Handle("POST /api/me/email-verification/resend",
			s.requireUser(http.HandlerFunc(s.handleResendVerification)))
		mux.Handle("GET /api/account/export",
			s.requireUser(http.HandlerFunc(s.handleExportAccount)))
		mux.Handle("POST /api/account/delete",
			s.requireUser(s.notInDemo(http.HandlerFunc(s.handleDeleteAccount))))
		mux.Handle("POST /api/invitations/accept",
			s.requireUser(http.HandlerFunc(s.handleAcceptInvitation)))
	}

	if s.invitations != nil && s.workspaces != nil {
		invitationRoute := func(h http.HandlerFunc) http.Handler {
			return s.requireUser(s.requireWorkspace(h))
		}
		mux.Handle("GET /api/workspaces/{ws}/invitations",
			invitationRoute(s.handleListInvitations))
		mux.Handle("POST /api/workspaces/{ws}/invitations",
			invitationRoute(s.notInDemo(http.HandlerFunc(s.handleCreateInvitation)).ServeHTTP))
		mux.Handle("DELETE /api/workspaces/{ws}/invitations/{id}",
			invitationRoute(s.notInDemo(http.HandlerFunc(s.handleRevokeInvitation)).ServeHTTP))
	}

	if s.agents != nil {
		agentRoute := func(h http.HandlerFunc) http.Handler {
			return s.requireUser(s.requireWorkspace(h))
		}
		mux.Handle("GET /api/workspaces/{ws}/agents", agentRoute(s.handleListAgents))
		mux.Handle("POST /api/workspaces/{ws}/agents", s.requireVerified(agentRoute(s.handleCreateAgent)))
		mux.Handle("GET /api/workspaces/{ws}/agents/{id}", agentRoute(s.handleGetAgent))
		mux.Handle("PATCH /api/workspaces/{ws}/agents/{id}", agentRoute(s.handleUpdateAgent))
		mux.Handle("DELETE /api/workspaces/{ws}/agents/{id}", agentRoute(s.handleDeleteAgent))
	}

	if s.issues != nil {
		issueRoute := func(h http.HandlerFunc) http.Handler {
			return s.requireUser(s.requireWorkspace(h))
		}
		mux.Handle("GET /api/workspaces/{ws}/issues", issueRoute(s.handleListIssues))
		mux.Handle("POST /api/workspaces/{ws}/issues", issueRoute(s.handleCreateIssue))
		mux.Handle("GET /api/workspaces/{ws}/issues/{id}", issueRoute(s.handleGetIssue))
		mux.Handle("POST /api/workspaces/{ws}/issues/{id}/turns/{turn}/pass", issueRoute(s.handlePassTurn))
		mux.Handle("POST /api/workspaces/{ws}/issues/{id}/turns/{turn}/approve", issueRoute(s.handleApproveTurn))
		mux.Handle("POST /api/workspaces/{ws}/issues/{id}/turns/{turn}/assign", issueRoute(s.handleAssignTurn))
		mux.Handle("POST /api/workspaces/{ws}/issues/{id}/turns/{turn}/skip", issueRoute(s.handleSkipTurn))
		if s.store != nil && s.hub != nil {
			mux.Handle("GET /api/workspaces/{ws}/issues/{id}/events", issueRoute(s.handleIssueEvents))
		}
		mux.Handle("GET /api/workspaces/{ws}/issues/{id}/runs", issueRoute(s.handleListRuns))
		mux.Handle("GET /api/workspaces/{ws}/runs/{runID}/events", issueRoute(s.handleListRunEvents))
		mux.Handle("POST /api/workspaces/{ws}/runs/{runID}/cancel", issueRoute(s.handleCancelRun))
	}

	if s.runtimes != nil {
		runtimeRoute := func(h http.HandlerFunc) http.Handler {
			return s.requireUser(s.requireWorkspace(h))
		}
		mux.Handle("GET /api/workspaces/{ws}/runtimes", runtimeRoute(s.handleListRuntimes))
		mux.Handle("POST /api/workspaces/{ws}/runtimes",
			s.notInDemo(s.requireVerified(runtimeRoute(s.handleCreateRuntime))))
		mux.Handle("POST /api/workspaces/{ws}/runtimes/{runtimeID}/rotate",
			s.notInDemo(runtimeRoute(s.handleRotateRuntime)))
		mux.Handle("POST /api/workspaces/{ws}/runtimes/{runtimeID}/revoke",
			s.notInDemo(runtimeRoute(s.handleRevokeRuntime)))
		mux.Handle("DELETE /api/workspaces/{ws}/runtimes/{runtimeID}",
			s.notInDemo(runtimeRoute(s.handleRevokeRuntime)))
	}

	if s.runtimes != nil && s.execution != nil {
		daemon := func(h http.HandlerFunc) http.Handler {
			return s.daemonAuth(h)
		}
		mux.Handle("POST /api/daemon/heartbeat", daemon(s.handleDaemonHeartbeat))
		mux.Handle("GET /api/daemon/runs/claim", daemon(s.handleDaemonClaim))
		mux.Handle("POST /api/daemon/runs/{runID}/heartbeat", daemon(s.handleDaemonRunHeartbeat))
		mux.Handle("POST /api/daemon/runs/{runID}/events", daemon(s.handleDaemonEvents))
		mux.Handle("POST /api/daemon/runs/{runID}/complete", daemon(s.handleDaemonComplete))
		mux.Handle("POST /api/daemon/runs/{runID}/fail", daemon(s.handleDaemonFail))
	}

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		s.writeServiceError(w, r, apperr.NotFound("not_found", "找不到该路由"))
	})

	var handler http.Handler = mux
	handler = s.withIdempotency(handler)
	handler = s.withCSRF(handler)
	handler = s.withSession(handler)
	handler = s.withRateLimits(handler)
	handler = withSecurityHeaders(handler)
	handler = withCORS(s.cfg.WebOrigin, handler)
	handler = withLogging(s.logger, s.metrics, s.reporter, handler)
	handler = withRecovery(s.logger, handler)
	handler = withRequestID(s.cfg.TrustProxy, handler)
	return handler
}
