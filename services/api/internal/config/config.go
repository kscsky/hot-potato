package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Env                     string
	HTTPAddr                string
	DatabaseURL             string
	SessionSecret           []byte
	WebOrigin               string
	PublicURL               string
	EmailSender             string
	AutoVerifyEmails        bool
	SMTPAddr                string
	SMTPUsername            string
	SMTPPassword            string
	SMTPFrom                string
	Release                 string
	MinDaemonVersion        string
	MetricsAddr             string
	SentryDSN               string
	TrustProxy              bool
	RunEventMaxBytes        int64
	RunEventRetentionDays   int
	DemoMode                bool
	SupportEmail            string
	AutoMigrate             bool
	MockRunner              bool
	MockRunnerSeed          *int64
	LogLevel                slog.Level
	InstanceID              string
	RealtimeBackend         string
	RateLimitBackend        string
	StorageBackend          string
	StorageDir              string
	S3Bucket                string
	S3Region                string
	S3Endpoint              string
	S3AccessKey             string
	S3SecretKey             string
	S3ForcePathStyle        bool
	GitHubClientID          string
	GitHubClientSecret      string
	GitHubWebhookSecret     string
	GitHubAPIBase           string
	GitHubOAuthBase         string
	SlackAPIBase            string
	TelegramAPIBase         string
	LarkAPIBase             string
	EmbeddingEnabled        bool
	EmbeddingBaseURL        string
	EmbeddingAPIKey         string
	EmbeddingModel          string
	EmbeddingDimensions     int
	EmbeddingBatchSize      int
	EmbeddingTimeout        time.Duration
	EmbeddingSendDimensions bool
	PushEnabled             bool
	ExpoPushURL             string
	SaaSEnabled             bool
	BillingPortalURL        string
	BillingWebhookSecret    string
	StripeSecretKey         string
	StripeWebhookSecret     string
	StripeAPIBase           string
	StripePriceTeam         string
	StripePriceEnterprise   string
}

func Load() (Config, error) {
	cfg := Config{
		Env:                     envOr("HP_ENV", "development"),
		HTTPAddr:                strings.TrimSpace(os.Getenv("HP_HTTP_ADDR")),
		DatabaseURL:             strings.TrimSpace(os.Getenv("HP_DATABASE_URL")),
		WebOrigin:               strings.TrimSpace(envOr("HP_WEB_ORIGIN", "http://localhost:3000")),
		EmailSender:             strings.ToLower(strings.TrimSpace(envOr("HP_EMAIL_SENDER", "log"))),
		AutoVerifyEmails:        boolEnv("HP_AUTO_VERIFY_EMAILS", false),
		SMTPAddr:                strings.TrimSpace(os.Getenv("HP_SMTP_ADDR")),
		SMTPUsername:            strings.TrimSpace(os.Getenv("HP_SMTP_USERNAME")),
		SMTPPassword:            os.Getenv("HP_SMTP_PASSWORD"),
		SMTPFrom:                strings.TrimSpace(os.Getenv("HP_SMTP_FROM")),
		Release:                 envOr("HP_RELEASE", "dev"),
		MinDaemonVersion:        envOr("HP_MIN_DAEMON_VERSION", ""),
		MetricsAddr:             envOr("HP_METRICS_ADDR", "127.0.0.1:9090"),
		SentryDSN:               strings.TrimSpace(os.Getenv("HP_SENTRY_DSN")),
		TrustProxy:              boolEnv("HP_TRUST_PROXY", false),
		RunEventMaxBytes:        int64Env("HP_RUN_EVENT_MAX_BYTES", 1<<20),
		RunEventRetentionDays:   intEnv("HP_RUN_EVENT_RETENTION_DAYS", 30),
		DemoMode:                boolEnv("HP_DEMO_MODE", false),
		SupportEmail:            strings.TrimSpace(os.Getenv("HP_SUPPORT_EMAIL")),
		AutoMigrate:             boolEnv("HP_AUTO_MIGRATE", true),
		MockRunner:              boolEnv("HP_MOCK_RUNNER", false),
		LogLevel:                parseLevel(envOr("HP_LOG_LEVEL", "info")),
		InstanceID:              instanceID(),
		RealtimeBackend:         strings.ToLower(strings.TrimSpace(envOr("HP_REALTIME_BACKEND", "memory"))),
		RateLimitBackend:        strings.ToLower(strings.TrimSpace(envOr("HP_RATE_LIMIT_BACKEND", "memory"))),
		StorageBackend:          strings.ToLower(strings.TrimSpace(envOr("HP_STORAGE", "local"))),
		StorageDir:              strings.TrimSpace(envOr("HP_STORAGE_DIR", "data/storage")),
		S3Bucket:                strings.TrimSpace(os.Getenv("HP_S3_BUCKET")),
		S3Region:                strings.TrimSpace(envOr("HP_S3_REGION", "us-east-1")),
		S3Endpoint:              strings.TrimSpace(os.Getenv("HP_S3_ENDPOINT")),
		S3AccessKey:             strings.TrimSpace(os.Getenv("HP_S3_ACCESS_KEY")),
		S3SecretKey:             os.Getenv("HP_S3_SECRET_KEY"),
		S3ForcePathStyle:        boolEnv("HP_S3_FORCE_PATH_STYLE", false),
		GitHubClientID:          strings.TrimSpace(os.Getenv("HP_GITHUB_CLIENT_ID")),
		GitHubClientSecret:      os.Getenv("HP_GITHUB_CLIENT_SECRET"),
		GitHubWebhookSecret:     os.Getenv("HP_GITHUB_WEBHOOK_SECRET"),
		GitHubAPIBase:           strings.TrimRight(envOr("HP_GITHUB_API_BASE", "https://api.github.com"), "/"),
		GitHubOAuthBase:         strings.TrimRight(envOr("HP_GITHUB_OAUTH_BASE", "https://github.com"), "/"),
		SlackAPIBase:            strings.TrimRight(envOr("HP_SLACK_API_BASE", "https://slack.com"), "/"),
		TelegramAPIBase:         strings.TrimRight(envOr("HP_TELEGRAM_API_BASE", "https://api.telegram.org"), "/"),
		LarkAPIBase:             strings.TrimRight(envOr("HP_LARK_API_BASE", "https://open.larksuite.com"), "/"),
		EmbeddingEnabled:        boolEnv("HP_EMBEDDING_ENABLED", false),
		EmbeddingBaseURL:        strings.TrimRight(strings.TrimSpace(os.Getenv("HP_EMBEDDING_BASE_URL")), "/"),
		EmbeddingAPIKey:         os.Getenv("HP_EMBEDDING_API_KEY"),
		EmbeddingModel:          strings.TrimSpace(os.Getenv("HP_EMBEDDING_MODEL")),
		EmbeddingDimensions:     intEnv("HP_EMBEDDING_DIMENSIONS", 1536),
		EmbeddingBatchSize:      intEnv("HP_EMBEDDING_BATCH_SIZE", 32),
		EmbeddingTimeout:        durationEnv("HP_EMBEDDING_TIMEOUT", 10*time.Second),
		EmbeddingSendDimensions: boolEnv("HP_EMBEDDING_SEND_DIMENSIONS", true),
		PushEnabled:             boolEnv("HP_PUSH_ENABLED", false),
		ExpoPushURL:             strings.TrimSpace(envOr("HP_EXPO_PUSH_URL", "https://exp.host/--/api/v2/push/send")),
		SaaSEnabled:             boolEnv("HP_SAAS", false),
		BillingPortalURL:        strings.TrimRight(strings.TrimSpace(os.Getenv("HP_BILLING_PORTAL_URL")), "/"),
		BillingWebhookSecret:    os.Getenv("HP_BILLING_WEBHOOK_SECRET"),
		StripeSecretKey:         os.Getenv("HP_STRIPE_SECRET_KEY"),
		StripeWebhookSecret:     strings.TrimSpace(os.Getenv("HP_STRIPE_WEBHOOK_SECRET")),
		StripeAPIBase:           strings.TrimRight(envOr("HP_STRIPE_API_BASE", "https://api.stripe.com"), "/"),
		StripePriceTeam:         strings.TrimSpace(os.Getenv("HP_STRIPE_PRICE_TEAM")),
		StripePriceEnterprise:   strings.TrimSpace(os.Getenv("HP_STRIPE_PRICE_ENTERPRISE")),
	}

	switch cfg.Env {
	case "development", "test", "production":
	default:
		return Config{}, fmt.Errorf("HP_ENV must be development, test, or production (got %q)", cfg.Env)
	}
	if cfg.HTTPAddr == "" {
		return Config{}, errors.New("HP_HTTP_ADDR is required")
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("HP_DATABASE_URL is required")
	}

	secret := os.Getenv("HP_SESSION_SECRET")
	if len(secret) < 32 {
		return Config{}, errors.New("HP_SESSION_SECRET is required and must be at least 32 characters")
	}
	cfg.SessionSecret = []byte(secret)

	if cfg.WebOrigin == "" {
		return Config{}, errors.New("HP_WEB_ORIGIN is required")
	}
	if cfg.RunEventMaxBytes <= 0 {
		return Config{}, errors.New("HP_RUN_EVENT_MAX_BYTES must be positive")
	}
	if cfg.RunEventRetentionDays <= 0 {
		return Config{}, errors.New("HP_RUN_EVENT_RETENTION_DAYS must be positive")
	}
	if cfg.RealtimeBackend != "memory" && cfg.RealtimeBackend != "postgres" {
		return Config{}, errors.New("HP_REALTIME_BACKEND must be memory or postgres")
	}
	if cfg.RateLimitBackend != "memory" && cfg.RateLimitBackend != "postgres" {
		return Config{}, errors.New("HP_RATE_LIMIT_BACKEND must be memory or postgres")
	}
	if cfg.StorageBackend != "local" && cfg.StorageBackend != "s3" {
		return Config{}, errors.New("HP_STORAGE must be local or s3")
	}
	if cfg.StorageBackend == "local" && cfg.StorageDir == "" {
		return Config{}, errors.New("HP_STORAGE_DIR is required for local storage")
	}
	if cfg.StorageBackend == "s3" && cfg.S3Bucket == "" {
		return Config{}, errors.New("HP_S3_BUCKET is required for s3 storage")
	}
	if cfg.EmbeddingEnabled {
		if cfg.EmbeddingBaseURL == "" {
			return Config{}, errors.New("HP_EMBEDDING_BASE_URL is required when embeddings are enabled")
		}
		if cfg.EmbeddingModel == "" {
			return Config{}, errors.New("HP_EMBEDDING_MODEL is required when embeddings are enabled")
		}
		if cfg.EmbeddingDimensions <= 0 {
			return Config{}, errors.New("HP_EMBEDDING_DIMENSIONS must be positive")
		}
		if cfg.EmbeddingBatchSize <= 0 {
			cfg.EmbeddingBatchSize = 32
		}
	}
	cfg.PublicURL = strings.TrimSpace(envOr("HP_PUBLIC_URL", cfg.WebOrigin))

	switch cfg.EmailSender {
	case "log", "smtp":
	default:
		return Config{}, fmt.Errorf("HP_EMAIL_SENDER must be log or smtp (got %q)", cfg.EmailSender)
	}
	if cfg.Env == "production" {
		if cfg.MockRunner {
			return Config{}, errors.New("HP_MOCK_RUNNER must be disabled in production")
		}
		if cfg.AutoMigrate {
			return Config{}, errors.New("HP_AUTO_MIGRATE must be false in production; run cmd/migrate explicitly")
		}
		if !strings.HasPrefix(cfg.WebOrigin, "https://") {
			return Config{}, errors.New("HP_WEB_ORIGIN must use https in production")
		}
		if !strings.HasPrefix(cfg.PublicURL, "https://") {
			return Config{}, errors.New("HP_PUBLIC_URL must use https in production")
		}
		if placeholderSecret(string(cfg.SessionSecret)) {
			return Config{}, errors.New("HP_SESSION_SECRET still uses a placeholder value")
		}
		if defaultDatabasePassword(cfg.DatabaseURL) {
			return Config{}, errors.New("HP_DATABASE_URL must not use an empty or default password")
		}
		if !validSupportEmail(cfg.SupportEmail) {
			return Config{}, errors.New("HP_SUPPORT_EMAIL is required in production")
		}
		if !cfg.DemoMode {
			if cfg.EmailSender != "smtp" {
				return Config{}, errors.New("HP_EMAIL_SENDER must be smtp in production")
			}
			if cfg.SMTPAddr == "" || cfg.SMTPFrom == "" {
				return Config{}, errors.New("HP_SMTP_ADDR and HP_SMTP_FROM are required in production")
			}
		} else {
			demoPassword := os.Getenv("HP_DEMO_PASSWORD")
			if demoPassword == "" || demoPassword == "hot-potato-demo" {
				return Config{}, errors.New("HP_DEMO_MODE requires a non-default HP_DEMO_PASSWORD")
			}
		}
	}

	if raw := strings.TrimSpace(os.Getenv("HP_MOCK_RUNNER_SEED")); raw != "" {
		seed, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return Config{}, fmt.Errorf("HP_MOCK_RUNNER_SEED must be an integer: %w", err)
		}
		cfg.MockRunnerSeed = &seed
	}

	return cfg, nil
}

func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func boolEnv(key string, fallback bool) bool {
	raw, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(raw) == "" {
		return fallback
	}
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}

func placeholderSecret(secret string) bool {
	lower := strings.ToLower(secret)
	for _, marker := range []string{"replace-with", "changeme", "change-me", "example-secret"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func defaultDatabasePassword(databaseURL string) bool {
	parsed, err := url.Parse(databaseURL)
	if err != nil {
		return true
	}
	password, ok := parsed.User.Password()
	if !ok || strings.TrimSpace(password) == "" {
		return true
	}
	switch strings.ToLower(password) {
	case "postgres", "password", "hotpotato", "changeme",
		"replace-with-a-long-random-password":
		return true
	}
	return false
}

func validSupportEmail(email string) bool {
	return strings.Contains(email, "@") && len(email) <= 254 && !strings.ContainsAny(email, " \t\r\n")
}

func intEnv(key string, fallback int) int {
	raw, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(raw) == "" {
		return fallback
	}
	value, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return fallback
	}
	return value
}

func durationEnv(key string, fallback time.Duration) time.Duration {
	raw, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(raw) == "" {
		return fallback
	}
	value, err := time.ParseDuration(strings.TrimSpace(raw))
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}

func int64Env(key string, fallback int64) int64 {
	raw, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(raw) == "" {
		return fallback
	}
	value, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil {
		return fallback
	}
	return value
}

func parseLevel(raw string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func instanceID() string {
	if value := strings.TrimSpace(os.Getenv("HP_INSTANCE_ID")); value != "" {
		return value
	}
	host, _ := os.Hostname()
	if strings.TrimSpace(host) == "" {
		host = "api"
	}
	return host + "-" + strconv.Itoa(os.Getpid())
}
