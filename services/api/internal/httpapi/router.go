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
	DB             Pinger
	Store          *store.Store
	Hub            *realtime.Hub
	Auth           *service.Auth
	Accounts       *service.Accounts
	Invitations    *service.Invitations
	Workspaces     *service.Workspaces
	Agents         *service.Agents
	Issues         *service.Issues
	Squads         *service.Squads
	Playbooks      *service.Playbooks
	Projects       *service.Projects
	Knowledge      *service.Knowledge
	Skills         *service.Skills
	Usage          *service.Usage
	MCP            *service.MCP
	Autopilots     *service.Autopilots
	Repositories   *service.Repositories
	Artifacts      *service.Artifacts
	Integrations   *service.Integrations
	IssueLinks     *service.IssueLinks
	Runtimes       *service.Runtimes
	Execution      *service.Execution
	Invocations    *service.Invocations
	Triggers       *service.TriggerEndpoints
	Channels       *service.Channels
	Chat           *service.Chat
	Tokens         *service.Tokens
	CLI            *service.CLI
	Devices        *service.Devices
	Storage        *service.StorageService
	VCS            *service.VCS
	SaaS           *service.Organizations
	Comments       *service.Comments
	Clarifications *service.Clarifications
	Inbox          *service.Inbox
	Notifications  *service.Notifications
	Metrics        *observability.Metrics
	Reporter       observability.Reporter
	AuthLimiter    ratelimit.Limiter
	WriteLimiter   ratelimit.Limiter
}

type Server struct {
	cfg            config.Config
	db             Pinger
	store          *store.Store
	hub            *realtime.Hub
	logger         *slog.Logger
	auth           *service.Auth
	accounts       *service.Accounts
	invitations    *service.Invitations
	workspaces     *service.Workspaces
	agents         *service.Agents
	issues         *service.Issues
	squads         *service.Squads
	playbooks      *service.Playbooks
	projects       *service.Projects
	knowledge      *service.Knowledge
	skills         *service.Skills
	usage          *service.Usage
	mcp            *service.MCP
	autopilots     *service.Autopilots
	repositories   *service.Repositories
	artifacts      *service.Artifacts
	integrations   *service.Integrations
	issueLinks     *service.IssueLinks
	runtimes       *service.Runtimes
	execution      *service.Execution
	invocations    *service.Invocations
	triggers       *service.TriggerEndpoints
	channels       *service.Channels
	chat           *service.Chat
	tokens         *service.Tokens
	cli            *service.CLI
	devices        *service.Devices
	storage        *service.StorageService
	vcs            *service.VCS
	saas           *service.Organizations
	comments       *service.Comments
	clarifications *service.Clarifications
	inbox          *service.Inbox
	notifications  *service.Notifications
	metrics        *observability.Metrics
	reporter       observability.Reporter
	startedAt      time.Time
	authLimiter    ratelimit.Limiter
	writeLimiter   ratelimit.Limiter
}

func New(cfg config.Config, deps Dependencies, logger *slog.Logger) *Server {
	return &Server{
		cfg:            cfg,
		db:             deps.DB,
		store:          deps.Store,
		hub:            deps.Hub,
		logger:         logger,
		auth:           deps.Auth,
		accounts:       deps.Accounts,
		invitations:    deps.Invitations,
		workspaces:     deps.Workspaces,
		agents:         deps.Agents,
		issues:         deps.Issues,
		squads:         deps.Squads,
		playbooks:      deps.Playbooks,
		projects:       deps.Projects,
		knowledge:      deps.Knowledge,
		skills:         deps.Skills,
		usage:          deps.Usage,
		mcp:            deps.MCP,
		autopilots:     deps.Autopilots,
		repositories:   deps.Repositories,
		artifacts:      deps.Artifacts,
		integrations:   deps.Integrations,
		issueLinks:     deps.IssueLinks,
		runtimes:       deps.Runtimes,
		execution:      deps.Execution,
		invocations:    deps.Invocations,
		triggers:       deps.Triggers,
		channels:       deps.Channels,
		chat:           deps.Chat,
		tokens:         deps.Tokens,
		cli:            deps.CLI,
		devices:        deps.Devices,
		storage:        deps.Storage,
		vcs:            deps.VCS,
		saas:           deps.SaaS,
		comments:       deps.Comments,
		clarifications: deps.Clarifications,
		inbox:          deps.Inbox,
		notifications:  deps.Notifications,
		metrics:        deps.Metrics,
		reporter:       deps.Reporter,
		startedAt:      time.Now().UTC(),
		authLimiter:    firstLimiter(deps.AuthLimiter, 20),
		writeLimiter:   firstLimiter(deps.WriteLimiter, 60),
	}
}

func firstLimiter(configured ratelimit.Limiter, limit int) ratelimit.Limiter {
	if configured != nil {
		return configured
	}
	return ratelimit.New(limit, time.Minute)
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /readyz", s.handleReady)
	mux.HandleFunc("GET /statusz", s.handleStatus)
	mux.HandleFunc("GET /api/public-config", s.handlePublicConfig)
	if s.triggers != nil {
		mux.HandleFunc("POST /api/triggers/{endpointID}", s.handleTriggerDelivery)
	}
	if s.channels != nil {
		mux.HandleFunc("POST /api/channels/slack/events", s.handleSlackEvents)
		mux.HandleFunc("POST /api/channels/lark/events", s.handleLarkEvents)
	}
	if s.vcs != nil {
		mux.HandleFunc("GET /api/vcs/github/callback", s.handleGitHubCallback)
		mux.HandleFunc("POST /api/vcs/github/webhook", s.handleGitHubWebhook)
	}
	if s.saas != nil {
		mux.HandleFunc("GET /api/auth/sso/{org}/start", s.handleSSOStart)
		mux.HandleFunc("GET /api/auth/sso/callback", s.handleSSOCallback)
		mux.HandleFunc("POST /api/billing/webhook", s.handleBillingWebhook)
	}
	if s.cli != nil {
		mux.HandleFunc("POST /api/cli/device", s.handleCLIDevice)
		mux.HandleFunc("POST /api/cli/token", s.handleCLIToken)
		mux.Handle("POST /api/cli/authorize", s.requireUser(http.HandlerFunc(s.handleCLIAuthorize)))
		mux.Handle("POST /api/cli/deny", s.requireUser(http.HandlerFunc(s.handleCLIDeny)))
	}
	if s.tokens != nil {
		mux.Handle("GET /api/me/tokens", s.requireUser(http.HandlerFunc(s.handleListPersonalTokens)))
		mux.Handle("POST /api/me/tokens", s.requireUser(http.HandlerFunc(s.handleCreatePersonalToken)))
		mux.Handle("DELETE /api/me/tokens/{id}", s.requireUser(http.HandlerFunc(s.handleRevokePersonalToken)))
	}
	if s.saas != nil {
		orgRoute := func(h http.HandlerFunc) http.Handler {
			return s.requireUser(http.HandlerFunc(h))
		}
		mux.Handle("GET /api/orgs", orgRoute(s.handleListOrganizations))
		mux.Handle("POST /api/orgs", orgRoute(s.handleCreateOrganization))
		mux.Handle("GET /api/orgs/{org}", orgRoute(s.handleGetOrganization))
		mux.Handle("PATCH /api/orgs/{org}", orgRoute(s.handleUpdateOrganization))
		mux.Handle("DELETE /api/orgs/{org}", orgRoute(s.handleDeleteOrganization))
		mux.Handle("GET /api/orgs/{org}/members", orgRoute(s.handleOrganizationMembers))
		mux.Handle("POST /api/orgs/{org}/members", orgRoute(s.handleAddOrganizationMember))
		mux.Handle("PATCH /api/orgs/{org}/members/{userID}", orgRoute(s.handleUpdateOrganizationMember))
		mux.Handle("DELETE /api/orgs/{org}/members/{userID}", orgRoute(s.handleRemoveOrganizationMember))
		mux.Handle("GET /api/orgs/{org}/workspaces", orgRoute(s.handleOrganizationWorkspaces))
		mux.Handle("POST /api/orgs/{org}/workspaces", orgRoute(s.handleOrganizationCreateWorkspace))
		mux.Handle("DELETE /api/orgs/{org}/workspaces/{ws}",
			orgRoute(s.handleOrganizationUnbindWorkspace))
		mux.Handle("GET /api/orgs/{org}/sso/oidc", orgRoute(s.handleOrganizationSSO))
		mux.Handle("PUT /api/orgs/{org}/sso/oidc", orgRoute(s.handleConfigureOrganizationSSO))
		mux.Handle("DELETE /api/orgs/{org}/sso/oidc", orgRoute(s.handleDeleteOrganizationSSO))
		mux.Handle("GET /api/orgs/{org}/domains", orgRoute(s.handleOrganizationDomains))
		mux.Handle("POST /api/orgs/{org}/domains", orgRoute(s.handleAddOrganizationDomain))
		mux.Handle("POST /api/orgs/{org}/domains/{id}/verify",
			orgRoute(s.handleVerifyOrganizationDomain))
		mux.Handle("DELETE /api/orgs/{org}/domains/{id}",
			orgRoute(s.handleDeleteOrganizationDomain))
		mux.Handle("GET /api/orgs/{org}/subscription", orgRoute(s.handleOrganizationSubscription))
		mux.Handle("GET /api/orgs/{org}/entitlements", orgRoute(s.handleOrganizationEntitlements))
		mux.Handle("GET /api/orgs/{org}/usage", orgRoute(s.handleOrganizationUsage))
		mux.Handle("GET /api/orgs/{org}/usage/export", orgRoute(s.handleOrganizationUsageExport))
		mux.Handle("POST /api/orgs/{org}/billing/portal", orgRoute(s.handleBillingPortal))
		mux.Handle("POST /api/orgs/{org}/billing/checkout", orgRoute(s.handleBillingCheckout))
	}

	if s.devices != nil {
		mux.Handle("GET /api/me/devices", s.requireUser(http.HandlerFunc(s.handleListDevices)))
		mux.Handle("DELETE /api/me/devices/{id}", s.requireUser(http.HandlerFunc(s.handleRevokeDevice)))
		mux.Handle("POST /api/me/push-tokens", s.requireUser(http.HandlerFunc(s.handleRegisterPushToken)))
		mux.Handle("DELETE /api/me/push-tokens/{id}", s.requireUser(http.HandlerFunc(s.handleDeletePushToken)))
	}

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
		mux.Handle("PATCH /api/workspaces/{ws}", s.requireUser(
			s.requireWorkspace(http.HandlerFunc(s.handleUpdateWorkspace)),
		))
		mux.Handle("DELETE /api/workspaces/{ws}", s.requireUser(
			s.requireWorkspace(http.HandlerFunc(s.handleDeleteWorkspace)),
		))
		mux.Handle("GET /api/workspaces/{ws}/members", s.requireUser(
			s.requireWorkspace(http.HandlerFunc(s.handleMembers)),
		))
		mux.Handle("PATCH /api/workspaces/{ws}/members/{userID}", s.requireUser(
			s.requireWorkspace(http.HandlerFunc(s.handleUpdateMemberRole)),
		))
		mux.Handle("DELETE /api/workspaces/{ws}/members/{userID}", s.requireUser(
			s.requireWorkspace(http.HandlerFunc(s.handleRemoveMember)),
		))
	}

	if s.auth != nil && s.accounts != nil {
		mux.HandleFunc("POST /api/auth/password/forgot", s.handleForgotPassword)
		mux.HandleFunc("POST /api/auth/password/reset", s.handleResetPassword)
		mux.Handle("GET /api/account/export",
			s.requireUser(http.HandlerFunc(s.handleExportAccount)))
		mux.Handle("POST /api/account/delete",
			s.requireUser(s.notInDemo(http.HandlerFunc(s.handleDeleteAccount))))
		mux.Handle("POST /api/invitations/accept",
			s.requireUser(http.HandlerFunc(s.handleAcceptInvitation)))
	}

	if s.notifications != nil {
		mux.Handle("GET /api/me/notifications",
			s.requireUser(http.HandlerFunc(s.handleListNotifications)))
		mux.Handle("POST /api/me/notifications/{id}/read",
			s.requireUser(http.HandlerFunc(s.handleMarkNotificationRead)))
		mux.Handle("POST /api/me/notifications/read-all",
			s.requireUser(http.HandlerFunc(s.handleMarkAllNotificationsRead)))
		if s.store != nil && s.hub != nil {
			mux.Handle("GET /api/me/events",
				s.requireUser(http.HandlerFunc(s.handleMyEvents)))
		}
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
		mux.Handle("POST /api/workspaces/{ws}/agents", agentRoute(s.handleCreateAgent))
		mux.Handle("GET /api/workspaces/{ws}/agents/{id}", agentRoute(s.handleGetAgent))
		mux.Handle("PATCH /api/workspaces/{ws}/agents/{id}", agentRoute(s.handleUpdateAgent))
		mux.Handle("DELETE /api/workspaces/{ws}/agents/{id}", agentRoute(s.handleDeleteAgent))
		mux.Handle("GET /api/workspaces/{ws}/agents/{id}/activity", agentRoute(s.handleAgentActivity))
		mux.Handle("POST /api/workspaces/{ws}/agents/{id}/default", agentRoute(s.handleSetAgentDefault))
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
		mux.Handle("POST /api/workspaces/{ws}/issues/{id}/turns/{turn}/accept-code", issueRoute(s.handleAcceptCode))
		mux.Handle("POST /api/workspaces/{ws}/issues/{id}/turns/{turn}/promote-artifact", issueRoute(s.handlePromoteArtifact))
		mux.Handle("POST /api/workspaces/{ws}/issues/{id}/turns/{turn}/assign", issueRoute(s.handleAssignTurn))
		mux.Handle("POST /api/workspaces/{ws}/issues/{id}/turns/{turn}/start", issueRoute(s.handleStartTurn))
		mux.Handle("POST /api/workspaces/{ws}/issues/{id}/turns/{turn}/skip", issueRoute(s.handleSkipTurn))
		mux.Handle("POST /api/workspaces/{ws}/issues/{id}/turns/{turn}/return", issueRoute(s.handleReturnTurn))
		mux.Handle("POST /api/workspaces/{ws}/issues/{id}/turns/{turn}/retry", issueRoute(s.handleRetryTurn))
		mux.Handle("GET /api/workspaces/{ws}/issues/{id}/clarification", issueRoute(s.handleGetClarification))
		mux.Handle("POST /api/workspaces/{ws}/issues/{id}/clarification/start", issueRoute(s.handleStartClarification))
		mux.Handle("POST /api/workspaces/{ws}/issues/{id}/clarification/answers", issueRoute(s.handleClarificationAnswers))
		mux.Handle("POST /api/workspaces/{ws}/issues/{id}/clarification/more", issueRoute(s.handleMoreClarification))
		mux.Handle("POST /api/workspaces/{ws}/issues/{id}/clarification/recheck", issueRoute(s.handleRecheckClarification))
		mux.Handle("POST /api/workspaces/{ws}/issues/{id}/clarification/confirm", issueRoute(s.handleConfirmClarification))
		mux.Handle("POST /api/workspaces/{ws}/issues/{id}/clarification/skip", issueRoute(s.handleSkipClarification))
		if s.store != nil && s.hub != nil {
			mux.Handle("GET /api/workspaces/{ws}/issues/{id}/events", issueRoute(s.handleIssueEvents))
		}
		mux.Handle("GET /api/workspaces/{ws}/issues/{id}/runs", issueRoute(s.handleListRuns))
		mux.Handle("GET /api/workspaces/{ws}/runs/{runID}/events", issueRoute(s.handleListRunEvents))
		mux.Handle("POST /api/workspaces/{ws}/runs/{runID}/cancel", issueRoute(s.handleCancelRun))
		if s.comments != nil {
			mux.Handle("GET /api/workspaces/{ws}/issues/{id}/comments", issueRoute(s.handleListComments))
			mux.Handle("POST /api/workspaces/{ws}/issues/{id}/comments", issueRoute(s.handleCreateComment))
			mux.Handle("PATCH /api/workspaces/{ws}/issues/{id}/comments/{commentID}",
				issueRoute(s.handleUpdateComment))
			mux.Handle("DELETE /api/workspaces/{ws}/issues/{id}/comments/{commentID}",
				issueRoute(s.handleDeleteComment))
		}
		if s.inbox != nil {
			mux.Handle("GET /api/workspaces/{ws}/inbox", issueRoute(s.handleInbox))
		}
	}

	if s.repositories != nil {
		repositoryRoute := func(h http.HandlerFunc) http.Handler {
			return s.requireUser(s.requireWorkspace(h))
		}
		mux.Handle("GET /api/workspaces/{ws}/repositories", repositoryRoute(s.handleListRepositories))
		mux.Handle("POST /api/workspaces/{ws}/repositories",
			s.notInDemo(repositoryRoute(s.handleCreateRepository)))
		mux.Handle("GET /api/workspaces/{ws}/repositories/{id}", repositoryRoute(s.handleGetRepository))
		mux.Handle("PATCH /api/workspaces/{ws}/repositories/{id}", repositoryRoute(s.handleUpdateRepository))
		mux.Handle("DELETE /api/workspaces/{ws}/repositories/{id}",
			repositoryRoute(s.handleArchiveRepository))
		mux.Handle("GET /api/workspaces/{ws}/repositories/{id}/status",
			repositoryRoute(s.handleRepositoryStatus))
	}

	if s.storage != nil {
		storageRoute := func(h http.HandlerFunc) http.Handler {
			return s.requireUser(s.requireWorkspace(h))
		}
		mux.Handle("GET /api/workspaces/{ws}/storage", storageRoute(s.handleStorageStatus))
		mux.Handle("POST /api/workspaces/{ws}/storage/verify", storageRoute(s.handleVerifyStorage))
	}

	if s.artifacts != nil {
		artifactRoute := func(h http.HandlerFunc) http.Handler {
			return s.requireUser(s.requireWorkspace(h))
		}
		mux.Handle("GET /api/workspaces/{ws}/issues/{id}/artifacts", artifactRoute(s.handleListArtifacts))
		mux.Handle("GET /api/workspaces/{ws}/artifacts/{artifactID}/download",
			artifactRoute(s.handleDownloadArtifact))
		mux.Handle("GET /api/workspaces/{ws}/artifacts/{artifactID}/diff",
			artifactRoute(s.handleArtifactDiff))
		mux.Handle("GET /api/workspaces/{ws}/issues/{id}/attachments", artifactRoute(s.handleListAttachments))
		mux.Handle("POST /api/workspaces/{ws}/issues/{id}/attachments",
			artifactRoute(s.handleUploadAttachment))
		mux.Handle("GET /api/workspaces/{ws}/attachments/{attachmentID}/download",
			artifactRoute(s.handleDownloadAttachment))
	}

	if s.squads != nil {
		squadRoute := func(h http.HandlerFunc) http.Handler {
			return s.requireUser(s.requireWorkspace(h))
		}
		mux.Handle("GET /api/workspaces/{ws}/squads", squadRoute(s.handleListSquads))
		mux.Handle("POST /api/workspaces/{ws}/squads",
			s.notInDemo(squadRoute(s.handleCreateSquad)))
		mux.Handle("GET /api/workspaces/{ws}/squads/{id}", squadRoute(s.handleGetSquad))
		mux.Handle("PATCH /api/workspaces/{ws}/squads/{id}", squadRoute(s.handleUpdateSquad))
		mux.Handle("DELETE /api/workspaces/{ws}/squads/{id}", squadRoute(s.handleDeleteSquad))
		mux.Handle("PUT /api/workspaces/{ws}/squads/{id}/members",
			squadRoute(s.handleReplaceSquadMembers))
	}

	if s.playbooks != nil {
		playbookRoute := func(h http.HandlerFunc) http.Handler {
			return s.requireUser(s.requireWorkspace(h))
		}
		mux.Handle("GET /api/workspaces/{ws}/playbooks", playbookRoute(s.handleListPlaybooks))
		mux.Handle("POST /api/workspaces/{ws}/playbooks",
			s.notInDemo(playbookRoute(s.handleCreatePlaybook)))
		mux.Handle("GET /api/workspaces/{ws}/playbooks/{id}", playbookRoute(s.handleGetPlaybook))
		mux.Handle("PUT /api/workspaces/{ws}/playbooks/{id}", playbookRoute(s.handleUpdatePlaybook))
		mux.Handle("DELETE /api/workspaces/{ws}/playbooks/{id}", playbookRoute(s.handleDeletePlaybook))
		mux.Handle("POST /api/workspaces/{ws}/playbooks/{id}/dispatch",
			playbookRoute(s.handleDispatchPlaybook))
	}

	if s.vcs != nil {
		vcsRoute := func(h http.HandlerFunc) http.Handler {
			return s.requireUser(s.requireWorkspace(h))
		}
		mux.Handle("GET /api/workspaces/{ws}/vcs/github", vcsRoute(s.handleGitHubStatus))
		mux.Handle("GET /api/workspaces/{ws}/vcs/github/start", vcsRoute(s.handleGitHubStart))
		mux.Handle("DELETE /api/workspaces/{ws}/vcs/github", vcsRoute(s.handleGitHubDisconnect))
		mux.Handle("GET /api/workspaces/{ws}/vcs/github/repositories",
			vcsRoute(s.handleGitHubRepositories))
		mux.Handle("POST /api/workspaces/{ws}/vcs/github/repositories/import",
			vcsRoute(s.handleGitHubImport))
		mux.Handle("GET /api/workspaces/{ws}/issues/{id}/pull-requests",
			vcsRoute(s.handleListPullRequests))
		mux.Handle("POST /api/workspaces/{ws}/issues/{id}/pull-requests",
			vcsRoute(s.handleCreatePullRequest))
		mux.Handle("GET /api/workspaces/{ws}/pull-requests/{id}",
			vcsRoute(s.handleGetPullRequest))
	}

	if s.invocations != nil {
		invocationRoute := func(h http.HandlerFunc) http.Handler {
			return s.requireUser(s.requireWorkspace(h))
		}
		mux.Handle("GET /api/workspaces/{ws}/invocations",
			invocationRoute(s.handleListInvocations))
		mux.Handle("GET /api/workspaces/{ws}/issues/{id}/invocations",
			invocationRoute(s.handleListIssueInvocations))
		mux.Handle("GET /api/workspaces/{ws}/invocations/{id}",
			invocationRoute(s.handleGetInvocation))
		mux.Handle("POST /api/workspaces/{ws}/invocations/{id}/cancel",
			invocationRoute(s.handleCancelInvocation))
		mux.Handle("POST /api/workspaces/{ws}/invocations/{id}/promote",
			invocationRoute(s.handlePromoteInvocation))
		mux.Handle("GET /api/workspaces/{ws}/invocations/{id}/events",
			invocationRoute(s.handleListInvocationEvents))
	}

	if s.triggers != nil {
		triggerRoute := func(h http.HandlerFunc) http.Handler {
			return s.requireUser(s.requireWorkspace(h))
		}
		mux.Handle("GET /api/workspaces/{ws}/trigger-endpoints",
			triggerRoute(s.handleListTriggerEndpoints))
		mux.Handle("POST /api/workspaces/{ws}/trigger-endpoints",
			triggerRoute(s.handleCreateTriggerEndpoint))
		mux.Handle("GET /api/workspaces/{ws}/trigger-endpoints/{id}",
			triggerRoute(s.handleGetTriggerEndpoint))
		mux.Handle("PATCH /api/workspaces/{ws}/trigger-endpoints/{id}",
			triggerRoute(s.handleUpdateTriggerEndpoint))
		mux.Handle("DELETE /api/workspaces/{ws}/trigger-endpoints/{id}",
			triggerRoute(s.handleDeleteTriggerEndpoint))
	}

	if s.channels != nil {
		channelRoute := func(h http.HandlerFunc) http.Handler {
			return s.requireUser(s.requireWorkspace(h))
		}
		mux.Handle("GET /api/workspaces/{ws}/channels", channelRoute(s.handleListChannels))
		mux.Handle("POST /api/workspaces/{ws}/channels", channelRoute(s.handleCreateChannel))
		mux.Handle("PATCH /api/workspaces/{ws}/channels/{id}", channelRoute(s.handleUpdateChannel))
		mux.Handle("DELETE /api/workspaces/{ws}/channels/{id}", channelRoute(s.handleDeleteChannel))
		mux.Handle("POST /api/workspaces/{ws}/channels/{id}/test", channelRoute(s.handleTestChannel))
	}

	if s.chat != nil {
		chatRoute := func(h http.HandlerFunc) http.Handler {
			return s.requireUser(s.requireWorkspace(h))
		}
		mux.Handle("GET /api/workspaces/{ws}/chats", chatRoute(s.handleListChats))
		mux.Handle("POST /api/workspaces/{ws}/chats", chatRoute(s.handleCreateChat))
		mux.Handle("GET /api/workspaces/{ws}/chats/{id}", chatRoute(s.handleGetChat))
		mux.Handle("PATCH /api/workspaces/{ws}/chats/{id}", chatRoute(s.handleUpdateChat))
		mux.Handle("GET /api/workspaces/{ws}/chats/{id}/messages", chatRoute(s.handleListChatMessages))
		mux.Handle("POST /api/workspaces/{ws}/chats/{id}/messages", chatRoute(s.handleCreateChatMessage))
		mux.Handle("GET /api/workspaces/{ws}/chats/{id}/events", chatRoute(s.handleChatEvents))
	}

	if s.projects != nil {
		projectRoute := func(h http.HandlerFunc) http.Handler {
			return s.requireUser(s.requireWorkspace(h))
		}
		mux.Handle("GET /api/workspaces/{ws}/projects", projectRoute(s.handleListProjects))
		mux.Handle("POST /api/workspaces/{ws}/projects",
			s.notInDemo(projectRoute(s.handleCreateProject)))
		mux.Handle("GET /api/workspaces/{ws}/projects/{id}", projectRoute(s.handleGetProject))
		mux.Handle("PATCH /api/workspaces/{ws}/projects/{id}", projectRoute(s.handleUpdateProject))
		mux.Handle("POST /api/workspaces/{ws}/projects/{id}/archive",
			projectRoute(s.handleArchiveProject))
		mux.Handle("POST /api/workspaces/{ws}/projects/{id}/restore",
			projectRoute(s.handleRestoreProject))
		mux.Handle("GET /api/workspaces/{ws}/projects/{id}/repositories",
			projectRoute(s.handleListProjectRepositories))
		mux.Handle("PUT /api/workspaces/{ws}/projects/{id}/repositories",
			projectRoute(s.handleReplaceProjectRepositories))
		mux.Handle("GET /api/workspaces/{ws}/projects/{id}/issues",
			projectRoute(s.handleListProjectIssues))
	}

	if s.knowledge != nil {
		knowledgeRoute := func(h http.HandlerFunc) http.Handler {
			return s.requireUser(s.requireWorkspace(h))
		}
		mux.Handle("GET /api/workspaces/{ws}/knowledge", knowledgeRoute(s.handleListKnowledge))
		mux.Handle("POST /api/workspaces/{ws}/knowledge",
			s.notInDemo(knowledgeRoute(s.handleCreateKnowledge)))
		mux.Handle("GET /api/workspaces/{ws}/knowledge/index-status",
			knowledgeRoute(s.handleKnowledgeIndexStatus))
		mux.Handle("GET /api/workspaces/{ws}/knowledge/model-profiles",
			knowledgeRoute(s.handleListKnowledgeModels))
		mux.Handle("POST /api/workspaces/{ws}/knowledge/model-profiles/test",
			s.notInDemo(knowledgeRoute(s.handleTestKnowledgeModel)))
		mux.Handle("POST /api/workspaces/{ws}/knowledge/model-profiles",
			s.notInDemo(knowledgeRoute(s.handleCreateKnowledgeModel)))
		mux.Handle("POST /api/workspaces/{ws}/knowledge/model-profiles/{id}/test",
			s.notInDemo(knowledgeRoute(s.handleTestSavedKnowledgeModel)))
		mux.Handle("POST /api/workspaces/{ws}/knowledge/model-profiles/{id}/activate",
			s.notInDemo(knowledgeRoute(s.handleActivateKnowledgeModel)))
		mux.Handle("DELETE /api/workspaces/{ws}/knowledge/model-profiles/{id}",
			s.notInDemo(knowledgeRoute(s.handleDeleteKnowledgeModel)))
		mux.Handle("POST /api/workspaces/{ws}/knowledge/reindex",
			knowledgeRoute(s.handleKnowledgeReindex))
		mux.Handle("GET /api/workspaces/{ws}/knowledge/reindex/{jobID}",
			knowledgeRoute(s.handleKnowledgeReindexStatus))
		mux.Handle("GET /api/workspaces/{ws}/knowledge/{id}", knowledgeRoute(s.handleGetKnowledge))
		mux.Handle("PATCH /api/workspaces/{ws}/knowledge/{id}", knowledgeRoute(s.handleUpdateKnowledge))
		mux.Handle("POST /api/workspaces/{ws}/knowledge/{id}/publish",
			s.notInDemo(knowledgeRoute(s.handlePublishKnowledge)))
		mux.Handle("POST /api/workspaces/{ws}/knowledge/{id}/index",
			s.notInDemo(knowledgeRoute(s.handleRetryKnowledgeIndex)))
		mux.Handle("GET /api/workspaces/{ws}/knowledge/entries/{id}/citations",
			knowledgeRoute(s.handleKnowledgeCitations))
		mux.Handle("POST /api/workspaces/{ws}/knowledge/{id}/archive",
			knowledgeRoute(s.handleArchiveKnowledge))
		mux.Handle("POST /api/workspaces/{ws}/knowledge/deposit",
			knowledgeRoute(s.handleDepositKnowledge))
		mux.Handle("GET /api/workspaces/{ws}/runs/{runID}/citations",
			knowledgeRoute(s.handleRunCitations))
		mux.Handle("PUT /api/workspaces/{ws}/runs/{runID}/citations/{entryID}/review",
			s.notInDemo(knowledgeRoute(s.handleReviewRunCitation)))
		mux.Handle("PATCH /api/workspaces/{ws}/issues/{id}", knowledgeRoute(s.handlePatchIssue))
	}

	if s.skills != nil {
		skillRoute := func(h http.HandlerFunc) http.Handler {
			return s.requireUser(s.requireWorkspace(h))
		}
		mux.Handle("GET /api/workspaces/{ws}/skills", skillRoute(s.handleListSkills))
		mux.Handle("POST /api/workspaces/{ws}/skills",
			s.notInDemo(skillRoute(s.handleCreateSkill)))
		mux.Handle("GET /api/workspaces/{ws}/skills/{id}", skillRoute(s.handleGetSkill))
		mux.Handle("PATCH /api/workspaces/{ws}/skills/{id}", skillRoute(s.handleUpdateSkill))
		mux.Handle("DELETE /api/workspaces/{ws}/skills/{id}", skillRoute(s.handleArchiveSkill))
		mux.Handle("GET /api/workspaces/{ws}/agents/{id}/skills", skillRoute(s.handleGetAgentSkills))
		mux.Handle("PUT /api/workspaces/{ws}/agents/{id}/skills", skillRoute(s.handleReplaceAgentSkills))
	}

	if s.usage != nil {
		usageRoute := func(h http.HandlerFunc) http.Handler {
			return s.requireUser(s.requireWorkspace(h))
		}
		mux.Handle("GET /api/workspaces/{ws}/usage", usageRoute(s.handleGetWorkspaceUsage))
	}

	if s.mcp != nil {
		mcpRoute := func(h http.HandlerFunc) http.Handler {
			return s.requireUser(s.requireWorkspace(h))
		}
		mux.Handle("GET /api/workspaces/{ws}/mcp-servers", mcpRoute(s.handleListMCPServers))
		mux.Handle("POST /api/workspaces/{ws}/mcp-servers",
			s.notInDemo(mcpRoute(s.handleCreateMCPServer)))
		mux.Handle("PATCH /api/workspaces/{ws}/mcp-servers/{id}", mcpRoute(s.handleUpdateMCPServer))
		mux.Handle("DELETE /api/workspaces/{ws}/mcp-servers/{id}", mcpRoute(s.handleArchiveMCPServer))
		mux.Handle("POST /api/workspaces/{ws}/mcp-servers/{id}/enabled", mcpRoute(s.handleSetMCPServerEnabled))
		mux.Handle("PUT /api/workspaces/{ws}/mcp-servers/{id}/agents", mcpRoute(s.handleReplaceMCPServerAgents))
		mux.Handle("PUT /api/workspaces/{ws}/mcp-servers/{id}/clarify-tools", mcpRoute(s.handleSetMCPClarifyTools))
		mux.Handle("GET /api/workspaces/{ws}/mcp-servers/{id}/secrets", mcpRoute(s.handleRevealMCPServerSecrets))
		mux.Handle("POST /api/workspaces/{ws}/mcp-servers/{id}/probe", mcpRoute(s.handleProbeMCPServer))
	}

	if s.autopilots != nil {
		autopilotRoute := func(h http.HandlerFunc) http.Handler {
			return s.requireUser(s.requireWorkspace(h))
		}
		mux.Handle("GET /api/workspaces/{ws}/autopilots", autopilotRoute(s.handleListAutopilots))
		mux.Handle("POST /api/workspaces/{ws}/autopilots",
			s.notInDemo(autopilotRoute(s.handleCreateAutopilot)))
		mux.Handle("PATCH /api/workspaces/{ws}/autopilots/{id}",
			autopilotRoute(s.handleUpdateAutopilot))
		mux.Handle("DELETE /api/workspaces/{ws}/autopilots/{id}",
			autopilotRoute(s.handleDeleteAutopilot))
		mux.Handle("POST /api/workspaces/{ws}/autopilots/{id}/run",
			autopilotRoute(s.handleRunAutopilot))
		mux.Handle("POST /api/workspaces/{ws}/autopilots/{id}/pause",
			autopilotRoute(s.handlePauseAutopilot))
	}

	if s.integrations != nil {
		integrationRoute := func(h http.HandlerFunc) http.Handler {
			return s.requireUser(s.requireWorkspace(h))
		}
		mux.Handle("GET /api/workspaces/{ws}/integrations",
			integrationRoute(s.handleListIntegrations))
		mux.Handle("POST /api/workspaces/{ws}/integrations",
			s.notInDemo(integrationRoute(s.handleCreateIntegration)))
		mux.Handle("PATCH /api/workspaces/{ws}/integrations/{id}",
			integrationRoute(s.handleUpdateIntegration))
		mux.Handle("DELETE /api/workspaces/{ws}/integrations/{id}",
			integrationRoute(s.handleDeleteIntegration))
	}

	if s.issueLinks != nil {
		issueLinkRoute := func(h http.HandlerFunc) http.Handler {
			return s.requireUser(s.requireWorkspace(h))
		}
		mux.Handle("GET /api/workspaces/{ws}/issues/{id}/links",
			issueLinkRoute(s.handleListIssueLinks))
		mux.Handle("POST /api/workspaces/{ws}/issues/{id}/links",
			issueLinkRoute(s.handleCreateIssueLink))
		mux.Handle("DELETE /api/workspaces/{ws}/issues/{id}/links/{linkID}",
			issueLinkRoute(s.handleDeleteIssueLink))
	}

	if s.runtimes != nil {
		runtimeRoute := func(h http.HandlerFunc) http.Handler {
			return s.requireUser(s.requireWorkspace(h))
		}
		mux.Handle("GET /api/adapters",
			s.requireUser(http.HandlerFunc(s.handleListAdapters)))
		mux.Handle("GET /api/workspaces/{ws}/adapters", runtimeRoute(s.handleListWorkspaceAdapters))
		mux.Handle("GET /api/workspaces/{ws}/runtimes", runtimeRoute(s.handleListRuntimes))
		mux.Handle("GET /api/workspaces/{ws}/runtimes/{runtimeID}", runtimeRoute(s.handleGetRuntime))
		mux.Handle("POST /api/workspaces/{ws}/runtimes",
			s.notInDemo(runtimeRoute(s.handleCreateRuntime)))
		mux.Handle("POST /api/workspaces/{ws}/runtimes/{runtimeID}/rotate",
			s.notInDemo(runtimeRoute(s.handleRotateRuntime)))
		mux.Handle("POST /api/workspaces/{ws}/runtimes/{runtimeID}/default",
			s.notInDemo(runtimeRoute(s.handleSetDefaultRuntime)))
		mux.Handle("PUT /api/workspaces/{ws}/runtimes/{runtimeID}/adapters",
			s.notInDemo(runtimeRoute(s.handleSetRuntimeAdapters)))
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
		mux.Handle("GET /api/daemon/repositories", daemon(s.handleDaemonRepositories))
		mux.Handle("POST /api/daemon/repositories/{id}/kind", daemon(s.handleDaemonRepositoryKind))
		mux.Handle("GET /api/daemon/runs/claim", daemon(s.handleDaemonClaim))
		mux.Handle("GET /api/daemon/runs/{runID}/context", daemon(s.handleDaemonRunContext))
		mux.Handle("POST /api/daemon/runs/{runID}/heartbeat", daemon(s.handleDaemonRunHeartbeat))
		mux.Handle("POST /api/daemon/runs/{runID}/events", daemon(s.handleDaemonEvents))
		mux.Handle("POST /api/daemon/runs/{runID}/complete", daemon(s.handleDaemonComplete))
		mux.Handle("POST /api/daemon/runs/{runID}/fail", daemon(s.handleDaemonFail))
		mux.Handle("POST /api/daemon/runs/{runID}/comments", daemon(s.handleDaemonComment))
		mux.Handle("POST /api/daemon/invocations/{invocationID}/events",
			daemon(s.handleDaemonInvocationEvents))
		mux.Handle("POST /api/daemon/invocations/{invocationID}/heartbeat",
			daemon(s.handleDaemonInvocationHeartbeat))
		mux.Handle("POST /api/daemon/invocations/{invocationID}/complete",
			daemon(s.handleDaemonInvocationComplete))
		mux.Handle("POST /api/daemon/invocations/{invocationID}/fail",
			daemon(s.handleDaemonInvocationFail))
		if s.mcp != nil {
			mux.Handle("POST /api/daemon/mcp-probes/{jobID}/result",
				daemon(s.handleDaemonMCPProbeResult))
		}
		if s.artifacts != nil {
			mux.Handle("POST /api/daemon/runs/{runID}/artifacts", daemon(s.handleDaemonArtifact))
		}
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
