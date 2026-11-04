package testutil

import (
	"context"
	"io"
	"log/slog"
	"os"
	"testing"

	"hotpotato/api/internal/store"
)

// OpenTestStore connects to TEST_DATABASE_URL, applies migrations, and clears
// every domain table. Packages that use it must run with -p 1 so parallel
// package test binaries do not truncate each other's data.
func OpenTestStore(t *testing.T) *store.Store {
	t.Helper()

	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	db, err := store.Open(ctx, url)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	if err := db.Migrate(ctx, logger); err != nil {
		db.Close()
		t.Fatalf("migrate test database: %v", err)
	}
	if _, err := db.Pool.Exec(ctx, `
		TRUNCATE TABLE
			idempotency_keys, outbox_events, activities, handoffs, runs, turns, issues,
			agents, memberships, workspaces, sessions, users
		RESTART IDENTITY CASCADE
	`); err != nil {
		db.Close()
		t.Fatalf("truncate test database: %v", err)
	}
	t.Cleanup(db.Close)
	return db
}
