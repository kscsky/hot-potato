package testutil

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"hotpotato/api/internal/store"
)

const (
	templateDatabase = "hotpotato_test_template"
	testLockKey      = int64(0x48505454)
)

var (
	templateMu    sync.Mutex
	templateReady bool
	processStore  *store.Store
)

// RunMain gives each test binary its own database created from the migrated
// template. Packages can then run in parallel without sharing tables.
func RunMain(m *testing.M) {
	rawURL := os.Getenv("TEST_DATABASE_URL")
	if rawURL == "" {
		os.Exit(m.Run())
	}

	ctx := context.Background()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := ensureTemplate(ctx, rawURL, logger); err != nil {
		fmt.Fprintln(os.Stderr, "prepare test template:", err)
		os.Exit(1)
	}
	name := fmt.Sprintf("hotpotato_test_%d_%s", os.Getpid(), randomSuffixOrExit())
	if err := createDatabase(ctx, rawURL, name); err != nil {
		fmt.Fprintln(os.Stderr, "create test database:", err)
		os.Exit(1)
	}
	db, err := store.Open(ctx, databaseURL(rawURL, name))
	if err != nil {
		_ = dropDatabase(ctx, rawURL, name)
		fmt.Fprintln(os.Stderr, "open test database:", err)
		os.Exit(1)
	}
	processStore = db

	code := m.Run()

	db.Close()
	if err := dropDatabase(ctx, rawURL, name); err != nil {
		fmt.Fprintln(os.Stderr, "drop test database:", err)
	}
	os.Exit(code)
}

// OpenTestStore truncates the per-process database and returns it. If a
// package does not call RunMain, it falls back to a fresh database per test.
func OpenTestStore(t *testing.T) *store.Store {
	t.Helper()

	rawURL := os.Getenv("TEST_DATABASE_URL")
	if rawURL == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	if processStore != nil {
		truncate(t, processStore)
		return processStore
	}

	ctx := context.Background()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := ensureTemplate(ctx, rawURL, logger); err != nil {
		t.Fatalf("prepare test template: %v", err)
	}
	name := fmt.Sprintf("hotpotato_test_%d_%s", os.Getpid(), randomSuffix(t))
	if err := createDatabase(ctx, rawURL, name); err != nil {
		t.Fatalf("create test database %s: %v", name, err)
	}
	db, err := store.Open(ctx, databaseURL(rawURL, name))
	if err != nil {
		_ = dropDatabase(ctx, rawURL, name)
		t.Fatalf("open test database %s: %v", name, err)
	}
	t.Cleanup(func() {
		db.Close()
		if err := dropDatabase(context.Background(), rawURL, name); err != nil {
			t.Errorf("drop test database %s: %v", name, err)
		}
	})
	return db
}

func truncate(t *testing.T, db *store.Store) {
	t.Helper()
	if _, err := db.Pool.Exec(context.Background(), `
		TRUNCATE TABLE
			integration_deliveries, integration_endpoints, integration_cursor,
			issue_links, autopilots, skills, agent_skills,
			knowledge_chunks, knowledge_entries, run_citations,
			playbooks, playbook_steps, squad_members, squads,
			notifications, issue_comments, issue_attachments, run_artifacts,
			idempotency_keys, outbox_events, activities, handoffs, runs, turns, issues,
			repositories, rate_limits,
			agents, memberships, workspaces, sessions, users
		RESTART IDENTITY CASCADE
	`); err != nil {
		t.Fatalf("truncate test database: %v", err)
	}
}

func ensureTemplate(ctx context.Context, rawURL string, logger *slog.Logger) error {
	templateMu.Lock()
	defer templateMu.Unlock()
	if templateReady {
		return nil
	}

	admin, err := pgx.Connect(ctx, rawURL)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer admin.Close(ctx)
	if _, err := admin.Exec(ctx, `SELECT pg_advisory_lock($1)`, testLockKey); err != nil {
		return fmt.Errorf("lock template: %w", err)
	}
	defer func() { _, _ = admin.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, testLockKey) }()

	var exists bool
	if err := admin.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)`,
		templateDatabase,
	).Scan(&exists); err != nil {
		return fmt.Errorf("check template: %w", err)
	}
	if !exists {
		if _, err := admin.Exec(ctx, `CREATE DATABASE "`+templateDatabase+`"`); err != nil {
			return fmt.Errorf("create template: %w", err)
		}
	}

	templateStore, err := store.Open(ctx, databaseURL(rawURL, templateDatabase))
	if err != nil {
		return fmt.Errorf("open template: %w", err)
	}
	if err := templateStore.Migrate(ctx, logger); err != nil {
		templateStore.Close()
		return fmt.Errorf("migrate template: %w", err)
	}
	templateStore.Close()
	templateReady = true
	return nil
}

func createDatabase(ctx context.Context, rawURL, name string) error {
	admin, err := pgx.Connect(ctx, rawURL)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer admin.Close(ctx)
	if _, err := admin.Exec(ctx, `SELECT pg_advisory_lock($1)`, testLockKey); err != nil {
		return fmt.Errorf("lock create: %w", err)
	}
	defer func() { _, _ = admin.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, testLockKey) }()
	if _, err := admin.Exec(ctx,
		`CREATE DATABASE "`+name+`" TEMPLATE "`+templateDatabase+`"`); err != nil {
		return err
	}
	return nil
}

func dropDatabase(ctx context.Context, rawURL, name string) error {
	if !strings.HasPrefix(name, "hotpotato_test_") {
		return fmt.Errorf("refusing to drop unexpected database %q", name)
	}
	admin, err := pgx.Connect(ctx, rawURL)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer admin.Close(ctx)
	_, err = admin.Exec(ctx, `DROP DATABASE IF EXISTS "`+name+`" WITH (FORCE)`)
	return err
}

func databaseURL(rawURL, name string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	parsed.Path = "/" + name
	return parsed.String()
}

func randomSuffix(t *testing.T) string {
	t.Helper()
	value, err := randomSuffixValue()
	if err != nil {
		t.Fatalf("random test database suffix: %v", err)
	}
	return value
}

func randomSuffixOrExit() string {
	value, err := randomSuffixValue()
	if err != nil {
		fmt.Fprintln(os.Stderr, "random test database suffix:", err)
		os.Exit(1)
	}
	return value
}

func randomSuffixValue() (string, error) {
	var buf [6]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf[:]), nil
}
