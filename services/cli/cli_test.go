package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func testEnvelope(data any) map[string]any {
	return map[string]any{"data": data, "error": nil}
}

func writeEnvelope(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(testEnvelope(data))
}

func TestLoginSavesTokenAndSelectsWorkspace(t *testing.T) {
	var polls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/cli/device":
			writeEnvelope(w, http.StatusOK, map[string]any{
				"device_code": "device-1", "user_code": "ABCD-EFGH",
				"verification_uri": "http://example.test/cli/authorize",
				"expires_in":       60, "interval": 1,
			})
		case "/api/cli/token":
			if polls.Add(1) == 1 {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"data": nil,
					"error": map[string]string{
						"code": "authorization_pending", "message": "等待确认",
					},
				})
				return
			}
			writeEnvelope(w, http.StatusOK, map[string]string{
				"access_token": "hp_pat_test", "token_type": "Bearer",
			})
		case "/api/me":
			if r.Header.Get("Authorization") != "Bearer hp_pat_test" {
				t.Errorf("authorization = %q", r.Header.Get("Authorization"))
			}
			writeEnvelope(w, http.StatusOK, map[string]any{
				"user": map[string]string{
					"id": "u1", "email": "demo@example.com", "display_name": "Demo",
				},
				"memberships": []map[string]string{{
					"workspace_id": "w1", "workspace_name": "Lab",
					"workspace_slug": "lab", "role": "owner",
				}},
				"csrf_token": "csrf",
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	configPath := filepath.Join(t.TempDir(), "config.json")
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), []string{
		"--config", configPath, "--server", server.URL,
		"login", "--no-browser",
	}, &stdout, &stderr, strings.NewReader(""))
	if code != 0 {
		t.Fatalf("login code=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "ABCD-EFGH") {
		t.Fatalf("login output = %s", stdout.String())
	}
	cfg, err := loadConfig(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Token != "hp_pat_test" || cfg.Workspace != "lab" || cfg.Server != server.URL {
		t.Fatalf("config = %+v", cfg)
	}

	stdout.Reset()
	stderr.Reset()
	code = run(context.Background(), []string{
		"--config", configPath, "whoami",
	}, &stdout, &stderr, strings.NewReader(""))
	if code != 0 || !strings.Contains(stdout.String(), "demo@example.com") {
		t.Fatalf("whoami code=%d out=%s err=%s", code, stdout.String(), stderr.String())
	}
}

func TestIssueCommandsUsePATAndCurrentTurn(t *testing.T) {
	var commentBody map[string]string
	var passBody map[string]any
	var approved bool
	turnID := "11111111-1111-1111-1111-111111111111"
	issueID := "22222222-2222-2222-2222-222222222222"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer hp_pat_test" {
			t.Errorf("authorization = %q", r.Header.Get("Authorization"))
		}
		detail := map[string]any{
			"issue": map[string]any{
				"id": issueID, "title": "测试任务", "status": "active",
				"description": "说明", "created_at": "2026-01-01T00:00:00Z",
			},
			"turns": []map[string]any{{
				"id": turnID, "position": 1, "title": "执行",
				"state": "ready", "holder_kind": "member",
				"holder_label": "Demo", "handoff": nil,
			}},
			"current_turn_id": turnID,
		}
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/issues"):
			writeEnvelope(w, http.StatusOK, map[string]any{
				"issues": []map[string]any{{
					"id": issueID, "title": "测试任务", "status": "active",
					"updated_at": "2026-01-01T00:00:00Z",
					"turn_count": 1, "done_count": 0,
					"current_turn": map[string]any{
						"id": turnID, "position": 1, "title": "执行",
						"state": "ready", "holder_label": "Demo",
					},
				}},
				"next_cursor": nil,
			})
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/issues/"+issueID):
			writeEnvelope(w, http.StatusOK, detail)
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/comments"):
			_ = json.NewDecoder(r.Body).Decode(&commentBody)
			writeEnvelope(w, http.StatusCreated, map[string]any{
				"id": "comment-1", "author_kind": "user", "author_label": "Demo",
				"body": commentBody["body"], "created_at": "2026-01-01T00:00:00Z",
			})
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/pass"):
			_ = json.NewDecoder(r.Body).Decode(&passBody)
			writeEnvelope(w, http.StatusOK, detail)
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/approve"):
			approved = true
			writeEnvelope(w, http.StatusOK, detail)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	base := []string{
		"--config", filepath.Join(t.TempDir(), "config.json"),
		"--server", server.URL, "--token", "hp_pat_test", "--workspace", "lab",
	}
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), append(base, "issue", "list", "--limit", "5"),
		&stdout, &stderr, strings.NewReader(""))
	if code != 0 || !strings.Contains(stdout.String(), "测试任务") {
		t.Fatalf("list code=%d out=%s err=%s", code, stdout.String(), stderr.String())
	}

	stdout.Reset()
	code = run(context.Background(), append(base, "issue", "comment", "--body", "上下文", issueID),
		&stdout, &stderr, strings.NewReader(""))
	if code != 0 || commentBody["body"] != "上下文" {
		t.Fatalf("comment code=%d body=%+v err=%s", code, commentBody, stderr.String())
	}

	stdout.Reset()
	code = run(context.Background(), append(base, "issue", "pass",
		"--summary", "完成", "--next-brief", "复核", issueID),
		&stdout, &stderr, strings.NewReader(""))
	if code != 0 || passBody["summary"] != "完成" || passBody["next_brief"] != "复核" {
		t.Fatalf("pass code=%d body=%+v err=%s", code, passBody, stderr.String())
	}

	stdout.Reset()
	code = run(context.Background(), append(base, "issue", "approve", issueID),
		&stdout, &stderr, strings.NewReader(""))
	if code != 0 || !approved {
		t.Fatalf("approve code=%d approved=%v err=%s", code, approved, stderr.String())
	}
}

func TestRunLogsJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/runs/run-1/events") {
			http.NotFound(w, r)
			return
		}
		writeEnvelope(w, http.StatusOK, map[string]any{
			"events": []map[string]any{{
				"id": 1, "seq": 1, "kind": "stdout", "content": "hello",
			}},
			"next_after": 1,
		})
	}))
	defer server.Close()
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), []string{
		"--config", filepath.Join(t.TempDir(), "config.json"),
		"--server", server.URL, "--token", "hp_pat_test", "--workspace", "lab",
		"--json", "run", "logs", "run-1",
	}, &stdout, &stderr, strings.NewReader(""))
	if code != 0 || !strings.Contains(stdout.String(), "hello") {
		t.Fatalf("logs code=%d out=%s err=%s", code, stdout.String(), stderr.String())
	}
}

func TestAPIErrorSurfacesCode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": nil,
			"error": map[string]string{
				"code": "pat_scope_denied", "message": "没有权限",
			},
		})
	}))
	defer server.Close()
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), []string{
		"--config", filepath.Join(t.TempDir(), "config.json"),
		"--server", server.URL, "--token", "hp_pat_test", "--workspace", "lab",
		"issue", "list",
	}, &stdout, &stderr, strings.NewReader(""))
	if code == 0 || !strings.Contains(stderr.String(), "pat_scope_denied") {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
}

func readAll(reader io.Reader) string {
	raw, _ := io.ReadAll(reader)
	return string(raw)
}
