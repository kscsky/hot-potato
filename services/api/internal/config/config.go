package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Env            string
	HTTPAddr       string
	DatabaseURL    string
	SessionSecret  []byte
	WebOrigin      string
	AutoMigrate    bool
	MockRunner     bool
	MockRunnerSeed *int64
	LogLevel       slog.Level
}

func Load() (Config, error) {
	cfg := Config{
		Env:         envOr("HP_ENV", "development"),
		HTTPAddr:    strings.TrimSpace(os.Getenv("HP_HTTP_ADDR")),
		DatabaseURL: strings.TrimSpace(os.Getenv("HP_DATABASE_URL")),
		WebOrigin:   strings.TrimSpace(envOr("HP_WEB_ORIGIN", "http://localhost:3000")),
		AutoMigrate: boolEnv("HP_AUTO_MIGRATE", true),
		MockRunner:  boolEnv("HP_MOCK_RUNNER", false),
		LogLevel:    parseLevel(envOr("HP_LOG_LEVEL", "info")),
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
	if cfg.Env == "production" && cfg.MockRunner {
		return Config{}, errors.New("HP_MOCK_RUNNER must be disabled in production")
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
