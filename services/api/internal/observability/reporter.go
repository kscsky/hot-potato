package observability

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Reporter interface {
	Capture(ctx context.Context, err error, fields map[string]string)
}

type NoopReporter struct{}

func (NoopReporter) Capture(context.Context, error, map[string]string) {}

type SentryReporter struct {
	endpoint  string
	publicKey string
	release   string
	env       string
	logger    *slog.Logger
	client    *http.Client
}

func NewReporter(dsn, release, env string, logger *slog.Logger) (Reporter, error) {
	dsn = strings.TrimSpace(dsn)
	if dsn == "" {
		return NoopReporter{}, nil
	}
	parsed, err := url.Parse(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse HP_SENTRY_DSN: %w", err)
	}
	if parsed.User == nil || parsed.Host == "" {
		return nil, fmt.Errorf("HP_SENTRY_DSN must contain a public key and host")
	}
	publicKey := parsed.User.Username()
	project := strings.Trim(parsed.Path, "/")
	if publicKey == "" || project == "" {
		return nil, fmt.Errorf("HP_SENTRY_DSN must contain a public key and project id")
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &SentryReporter{
		endpoint:  fmt.Sprintf("%s://%s/api/%s/store/", parsed.Scheme, parsed.Host, project),
		publicKey: publicKey,
		release:   release,
		env:       env,
		logger:    logger,
		client:    &http.Client{Timeout: 5 * time.Second},
	}, nil
}

func (s *SentryReporter) Capture(ctx context.Context, err error, fields map[string]string) {
	go func() {
		sendCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = ctx
		s.send(sendCtx, err, fields)
	}()
}

func (s *SentryReporter) send(ctx context.Context, err error, fields map[string]string) {
	eventID := newEventID()
	message := "http error"
	if err != nil {
		message = err.Error()
	}
	payload := map[string]any{
		"event_id":    eventID,
		"timestamp":   time.Now().UTC().Format(time.RFC3339Nano),
		"level":       "error",
		"platform":    "go",
		"release":     s.release,
		"environment": s.env,
		"message":     map[string]string{"formatted": message},
		"tags":        fields,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint, bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Sentry-Auth",
		"Sentry sentry_version=7, sentry_client=hot-potato/1.0, sentry_key="+s.publicKey)
	res, err := s.client.Do(req)
	if err != nil {
		s.logger.Warn("sentry report failed", "error", err)
		return
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		s.logger.Warn("sentry report rejected", "status", res.StatusCode)
	}
}

func newEventID() string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return fmt.Sprintf("%032x", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf[:])
}
