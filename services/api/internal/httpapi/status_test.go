package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"hotpotato/api/internal/config"
	"hotpotato/api/internal/store"
)

func TestStatuszReportsOK(t *testing.T) {
	env := newTestEnv(t)
	res, err := env.client().http.Get(env.base + "/statusz")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status code = %d", res.StatusCode)
	}
	var status statuszResponse
	if err := json.NewDecoder(res.Body).Decode(&status); err != nil {
		t.Fatal(err)
	}
	if status.Status != "ok" || status.Database != "ok" {
		t.Fatalf("status = %+v", status)
	}
	if status.Release != "test-release" || status.Instance != "test-instance" {
		t.Fatalf("release=%q instance=%q", status.Release, status.Instance)
	}
	if status.StartedAt.IsZero() {
		t.Fatal("started_at is zero")
	}
}

func TestStatuszUnavailableDoesNotLeakDatabaseURL(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	closed, err := store.Open(context.Background(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	closed.Close()

	cfg := config.Config{Release: "test-release"}
	server := New(cfg, Dependencies{DB: closed, Store: closed},
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/statusz", nil)
	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status code = %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "postgres://") {
		t.Fatalf("response leaked the database URL: %s", rec.Body.String())
	}
	var body statuszResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Status != "unavailable" || body.Database != "unavailable" {
		t.Fatalf("body = %+v", body)
	}
}
