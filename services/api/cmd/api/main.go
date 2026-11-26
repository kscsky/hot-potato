package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"hotpotato/api/internal/config"
	"hotpotato/api/internal/httpapi"
	"hotpotato/api/internal/mailer"
	"hotpotato/api/internal/observability"
	"hotpotato/api/internal/ratelimit"
	"hotpotato/api/internal/realtime"
	"hotpotato/api/internal/runner"
	"hotpotato/api/internal/service"
	"hotpotato/api/internal/storage"
	"hotpotato/api/internal/store"
)

func main() {
	if err := run(); err != nil {
		slog.Error("fatal", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: cfg.LogLevel,
	})).With("release", cfg.Release, "env", cfg.Env, "instance", cfg.InstanceID)
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	startCtx, cancelStart := context.WithTimeout(ctx, 20*time.Second)
	defer cancelStart()

	db, err := store.Open(startCtx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()

	if cfg.AutoMigrate {
		if err := db.Migrate(startCtx, logger); err != nil {
			return err
		}
	}

	hub := realtime.NewHub()
	publisher := realtime.NewPublisher(db, hub, logger)
	publisher.Backend = cfg.RealtimeBackend
	publisher.InstanceID = cfg.InstanceID
	go publisher.Run(ctx)

	execution := service.NewExecution(db)
	execution.EventMaxBytes = cfg.RunEventMaxBytes
	execution.EventRetentionDays = cfg.RunEventRetentionDays
	execution.MinDaemonVersion = cfg.MinDaemonVersion
	var authLimiter, writeLimiter ratelimit.Limiter = ratelimit.New(20, time.Minute), ratelimit.New(60, time.Minute)
	if cfg.RateLimitBackend == "postgres" {
		authLimiter = ratelimit.NewPostgres(db.Pool, "auth", 20, time.Minute)
		writeLimiter = ratelimit.NewPostgres(db.Pool, "write", 60, time.Minute)
		execution.CommentLimiter = ratelimit.NewPostgres(db.Pool, "agent_comment", 10, time.Minute)
	}
	go execution.RunMaintenance(ctx, logger)

	metrics := observability.NewMetrics(cfg.Release, cfg.InstanceID)
	go observability.NewRefresher(db, metrics).Run(ctx, logger)
	reporter, err := observability.NewReporter(cfg.SentryDSN, cfg.Release, cfg.Env, logger)
	if err != nil {
		return err
	}

	var sender mailer.Sender
	if cfg.DemoMode {
		sender = mailer.Noop{}
	} else {
		sender, err = mailer.New(cfg.EmailSender, mailer.Options{
			Addr:     cfg.SMTPAddr,
			Username: cfg.SMTPUsername,
			Password: cfg.SMTPPassword,
			From:     cfg.SMTPFrom,
			Logger:   logger,
		})
		if err != nil {
			return err
		}
	}
	emailer := service.Emailer{
		Sender:         sender,
		PublicURL:      cfg.PublicURL,
		ExposeDevLinks: cfg.Env != "production",
	}
	auth := service.NewAuth(db, cfg.SessionSecret)
	accounts := service.NewAccounts(db)
	accounts.Email = emailer
	invitations := service.NewInvitations(db)
	invitations.Email = emailer

	var objectStorage storage.Store
	if cfg.StorageBackend == "s3" {
		objectStorage, err = storage.NewS3(startCtx, storage.S3Config{
			Bucket: cfg.S3Bucket, Region: cfg.S3Region, Endpoint: cfg.S3Endpoint,
			AccessKey: cfg.S3AccessKey, SecretKey: cfg.S3SecretKey,
			ForcePathStyle: cfg.S3ForcePathStyle,
		})
	} else {
		objectStorage, err = storage.New(cfg.StorageBackend, cfg.StorageDir)
	}
	if err != nil {
		return err
	}
	artifacts := service.NewArtifacts(db, objectStorage)
	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if removed, err := artifacts.CleanupOrphans(ctx); err != nil {
					logger.Warn("artifact cleanup failed", "error", err)
				} else if removed > 0 {
					logger.Info("artifact cleanup", "removed", removed)
				}
			}
		}
	}()

	issues := service.NewIssues(db, cfg.MockRunner)
	playbooks := service.NewPlaybooks(db, issues)
	execution.Playbooks = playbooks
	autopilots := service.NewAutopilots(db, playbooks)
	integrations := service.NewIntegrations(db, cfg.SessionSecret, cfg.WebOrigin)
	knowledgeService := service.NewKnowledge(db)
	memoryIndex := service.NewMemoryIndex(db)
	if cfg.EmbeddingEnabled {
		memoryIndex.Embedder = service.NewOpenAIEmbedder(
			cfg.EmbeddingBaseURL, cfg.EmbeddingAPIKey, cfg.EmbeddingModel,
			cfg.EmbeddingDimensions, cfg.EmbeddingBatchSize, cfg.EmbeddingTimeout,
			cfg.EmbeddingSendDimensions,
		)
	}
	knowledgeService.Memory = memoryIndex
	knowledgeService.Box = service.NewSecretBox(cfg.SessionSecret)
	memoryIndex.Resolver = knowledgeService
	issues.Injections.Knowledge = knowledgeService
	if cfg.PushEnabled {
		pushDispatcher := service.NewPushDispatcher(db, cfg.ExpoPushURL)
		go pushDispatcher.Run(ctx, logger)
	}
	invocations := service.NewInvocations(db)
	triggers := service.NewTriggerEndpoints(db, invocations, cfg.SessionSecret)
	channels := service.NewChannels(db, invocations, cfg.SessionSecret)
	channels.SlackAPIBase = cfg.SlackAPIBase
	channels.TelegramBase = cfg.TelegramAPIBase
	channels.LarkBase = cfg.LarkAPIBase
	channels.InstanceID = cfg.InstanceID
	go channels.RunTelegram(ctx, logger)
	tokens := service.NewTokens(db)
	execution.Replier = channels
	workspacesService := service.NewWorkspaces(db)
	var saas *service.Organizations
	if cfg.SaaSEnabled {
		saas = service.NewOrganizations(
			db, workspacesService, auth, cfg.SessionSecret,
			cfg.PublicURL, cfg.WebOrigin, cfg.BillingPortalURL, cfg.BillingWebhookSecret,
		)
		saas.StripeSecretKey = cfg.StripeSecretKey
		saas.StripeWebhookSecret = cfg.StripeWebhookSecret
		saas.StripeAPIBase = cfg.StripeAPIBase
		saas.PriceTeam = cfg.StripePriceTeam
		saas.PriceEnterprise = cfg.StripePriceEnterprise
		issues.EntitlementCheck = func(ctx context.Context, workspaceID string) error {
			return saas.CheckWorkspaceEntitlement(ctx, workspaceID, "run")
		}
	}
	deps := httpapi.Dependencies{
		DB:           db,
		Store:        db,
		Hub:          hub,
		Auth:         auth,
		Accounts:     accounts,
		Invitations:  invitations,
		Workspaces:   workspacesService,
		Agents:       service.NewAgents(db),
		Issues:       issues,
		Squads:       service.NewSquads(db),
		Playbooks:    playbooks,
		Projects:     service.NewProjects(db),
		Autopilots:   autopilots,
		Integrations: integrations,
		Repositories: service.NewRepositories(db),
		Artifacts:    artifacts,
		IssueLinks:   service.NewIssueLinks(db),
		Knowledge:    knowledgeService,
		Skills:       service.NewSkills(db),
		Usage:        service.NewUsage(db),
		MCP:          service.NewMCP(db, cfg.SessionSecret),
		Runtimes:     service.NewRuntimes(db),
		Execution:    execution,
		Invocations:  invocations,
		Triggers:     triggers,
		Channels:     channels,
		Chat:         service.NewChat(db, invocations),
		Tokens:       tokens,
		CLI:          service.NewCLI(db, tokens, cfg.WebOrigin),
		Devices:      service.NewDevices(db),
		Storage:      service.NewStorageService(db, cfg.StorageBackend, objectStorage),
		VCS: service.NewVCS(
			db, cfg.SessionSecret, cfg.GitHubClientID, cfg.GitHubClientSecret,
			cfg.GitHubWebhookSecret, cfg.GitHubAPIBase, cfg.GitHubOAuthBase,
			cfg.PublicURL, cfg.WebOrigin,
		),
		SaaS:           saas,
		Comments:       service.NewComments(db),
		Clarifications: service.NewClarifications(db, issues, invocations),
		Inbox:          service.NewInbox(db),
		Notifications:  service.NewNotifications(db),
		Metrics:        metrics,
		Reporter:       reporter,
		AuthLimiter:    authLimiter,
		WriteLimiter:   writeLimiter,
	}
	execution.AutoPreflight = deps.Clarifications.AutoPreflightRecovered
	execution.ManualGateActive = func() bool { return !issues.MockEnabled }

	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           httpapi.New(cfg, deps, logger).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	var metricsServer *http.Server
	if cfg.MetricsAddr != "" && cfg.MetricsAddr != "off" {
		metricsServer = &http.Server{
			Addr:              cfg.MetricsAddr,
			Handler:           metrics.Handler(),
			ReadHeaderTimeout: 5 * time.Second,
		}
		go func() {
			logger.Info("metrics listening", "addr", cfg.MetricsAddr)
			if err := metricsServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				logger.Error("metrics server failed", "error", err)
			}
		}()
	}

	go func() {
		ticker := time.NewTicker(2 * time.Second)
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := integrations.Process(ctx, time.Now()); err != nil {
					logger.Warn("integration tick failed", "error", err)
				}
			}
		}
	}()

	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if count, err := autopilots.RunDue(ctx, time.Now()); err != nil {
					logger.Error("autopilot tick failed", "error", err)
				} else if count > 0 {
					logger.Info("autopilot dispatched", "count", count)
				}
			}
		}
	}()

	workerDone := make(chan struct{})
	if cfg.MockRunner {
		worker := runner.NewWorker(
			db,
			runner.NewMockRunner(cfg.MockRunnerSeed),
			logger,
			runner.DefaultConfig(),
		)
		go func() {
			defer close(workerDone)
			worker.Run(ctx)
		}()
		logger.Info("mock runner enabled")
	} else {
		close(workerDone)
	}

	serverErr := make(chan error, 1)
	go func() {
		logger.Info("api listening", "addr", cfg.HTTPAddr)
		serverErr <- server.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
		logger.Info("shutdown requested")
	case err := <-serverErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("http server: %w", err)
		}
	}

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	if metricsServer != nil {
		if err := metricsServer.Shutdown(shutdownCtx); err != nil {
			logger.Warn("metrics shutdown", "error", err)
		}
	}

	select {
	case <-workerDone:
	case <-time.After(5 * time.Second):
		logger.Warn("mock runner did not stop within 5s")
	}

	logger.Info("api stopped")
	return nil
}
