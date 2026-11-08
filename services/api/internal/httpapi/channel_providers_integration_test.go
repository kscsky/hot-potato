package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"hotpotato/api/internal/config"
)

func TestSlackOutboundAndReply(t *testing.T) {
	var mu sync.Mutex
	var messages []map[string]any
	var auth []string
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat.postMessage" {
			http.NotFound(w, r)
			return
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("slack body: %v", err)
		}
		mu.Lock()
		messages = append(messages, body)
		auth = append(auth, r.Header.Get("Authorization"))
		mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}))
	defer fake.Close()

	env := newTestEnvWithConfig(t, func(cfg *config.Config) {
		cfg.SlackAPIBase = fake.URL
	})
	client := env.client()
	client.register("slack@example.com")
	workspace := client.createWorkspace("Slack Lab", "slack-lab")
	runtime := client.createRuntime(workspace.ID, "本机")
	agent := client.createBoundAgent(workspace.ID, "Mash", runtime.Runtime.ID)
	client.daemonJSON("POST", "/api/daemon/heartbeat", runtime.Token, map[string]any{
		"version": "slack-test", "capabilities": map[string]bool{},
		"adapters": []string{"claude"},
	}, http.StatusOK, nil)
	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title: "Slack 闭环",
		Turns: []createTurnRequest{
			{HolderKind: "member", HolderID: mustMe(t, client).User.ID, Title: "人工"},
		},
	}, nil)

	var channel channelConnectionDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/channels", map[string]any{
		"provider": "slack", "external_team_id": "T-SLACK",
		"external_channel_id": "C-SLACK",
		"default_issue_id":    issue.Issue.ID,
		"default_agent_id":    agent.ID,
		"bot_token":           "xoxb-outbound",
		"signing_secret":      "slack-secret",
	}, client.csrf, nil, http.StatusCreated, &channel)

	client.do("POST", "/api/workspaces/"+workspace.ID+"/channels/"+channel.ID+"/test",
		nil, client.csrf, nil, http.StatusOK, nil)
	mu.Lock()
	if len(messages) != 1 || auth[0] != "Bearer xoxb-outbound" ||
		messages[0]["text"] != "Hot Potato 连接测试成功。" {
		t.Fatalf("slack test message = %+v auth=%v", messages, auth)
	}
	mu.Unlock()

	slackEvent, _ := json.Marshal(map[string]any{
		"type": "event_callback", "team_id": "T-SLACK",
		"event": map[string]any{
			"type": "message", "channel": "C-SLACK",
			"text": "Slack 里请接手", "ts": "1700000000.000200",
		},
	})
	slackTimestamp := strconv.FormatInt(time.Now().Unix(), 10)
	postSigned(t, client.base+"/api/channels/slack/events", map[string]string{
		"X-Slack-Request-Timestamp": slackTimestamp,
		"X-Slack-Signature":         signSlack("slack-secret", slackTimestamp, slackEvent),
	}, slackEvent, http.StatusOK, nil)

	var listed invocationsResponse
	client.do("GET", "/api/workspaces/"+workspace.ID+"/invocations?issue_id="+issue.Issue.ID,
		nil, "", nil, http.StatusOK, &listed)
	if len(listed.Invocations) != 1 || listed.Invocations[0].Source != "slack" {
		t.Fatalf("slack invocation = %+v", listed.Invocations)
	}
	claim := client.claimInvocation(runtime.Token)
	client.daemonJSON("POST", "/api/daemon/invocations/"+*claim.InvocationID+"/complete",
		runtime.Token, map[string]any{
			"lease_id": claim.LeaseID,
			"result":   map[string]any{"delivered": "已经接手。", "summary": "Slack 回答"},
		}, http.StatusOK, nil)
	mu.Lock()
	if len(messages) != 2 || messages[1]["thread_ts"] != "1700000000.000200" ||
		messages[1]["channel"] != "C-SLACK" {
		t.Fatalf("slack reply = %+v", messages)
	}
	mu.Unlock()
}

func TestTelegramPollingAndReply(t *testing.T) {
	var mu sync.Mutex
	var sent []map[string]any
	var polls int
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/getMe"):
			writeJSON(w, http.StatusOK, map[string]any{
				"ok": true, "result": map[string]any{
					"id": 42, "is_bot": true, "username": "hp_test_bot",
				},
			})
		case strings.HasSuffix(r.URL.Path, "/getUpdates"):
			mu.Lock()
			polls++
			current := polls
			mu.Unlock()
			if current > 1 {
				writeJSON(w, http.StatusOK, map[string]any{"ok": true, "result": []any{}})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"ok": true, "result": []any{map[string]any{
					"update_id": 100,
					"message": map[string]any{
						"message_id": 7, "text": "Telegram 里请接手",
						"from": map[string]any{"id": 9, "is_bot": false},
						"chat": map[string]any{"id": -100, "type": "group"},
					},
				}},
			})
		case strings.HasSuffix(r.URL.Path, "/sendMessage"):
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			sent = append(sent, body)
			mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "result": map[string]any{}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer fake.Close()

	env := newTestEnvWithConfig(t, func(cfg *config.Config) {
		cfg.TelegramAPIBase = fake.URL
	})
	client := env.client()
	client.register("telegram@example.com")
	workspace := client.createWorkspace("Telegram Lab", "telegram-lab")
	runtime := client.createRuntime(workspace.ID, "本机")
	agent := client.createBoundAgent(workspace.ID, "Mash", runtime.Runtime.ID)
	client.daemonJSON("POST", "/api/daemon/heartbeat", runtime.Token, map[string]any{
		"version": "telegram-test", "capabilities": map[string]bool{},
		"adapters": []string{"claude"},
	}, http.StatusOK, nil)
	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title: "Telegram 闭环",
		Turns: []createTurnRequest{
			{HolderKind: "member", HolderID: mustMe(t, client).User.ID, Title: "人工"},
		},
	}, nil)

	var channel channelConnectionDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/channels", map[string]any{
		"provider": "telegram", "external_team_id": "hp_test_bot",
		"external_channel_id": "",
		"default_issue_id":    issue.Issue.ID,
		"default_agent_id":    agent.ID,
		"bot_token":           "tg-token",
	}, client.csrf, nil, http.StatusCreated, &channel)

	if processed := env.channels.PollTelegramOnce(context.Background()); processed != 1 {
		t.Fatalf("telegram processed = %d", processed)
	}
	var listed invocationsResponse
	client.do("GET", "/api/workspaces/"+workspace.ID+"/invocations?issue_id="+issue.Issue.ID,
		nil, "", nil, http.StatusOK, &listed)
	if len(listed.Invocations) != 1 || listed.Invocations[0].Source != "telegram" {
		t.Fatalf("telegram invocation = %+v", listed.Invocations)
	}
	claim := client.claimInvocation(runtime.Token)
	client.daemonJSON("POST", "/api/daemon/invocations/"+*claim.InvocationID+"/complete",
		runtime.Token, map[string]any{
			"lease_id": claim.LeaseID,
			"result":   map[string]any{"delivered": "Telegram 回答。", "summary": "回答"},
		}, http.StatusOK, nil)
	mu.Lock()
	if len(sent) != 1 || sent[0]["chat_id"] != "-100" ||
		sent[0]["text"] != "Telegram 回答。" {
		t.Fatalf("telegram reply = %+v", sent)
	}
	mu.Unlock()

	if processed := env.channels.PollTelegramOnce(context.Background()); processed != 0 {
		t.Fatalf("telegram duplicate = %d", processed)
	}
}

func TestLarkEventsSignatureAndReply(t *testing.T) {
	var mu sync.Mutex
	var replies []map[string]any
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/tenant_access_token/internal"):
			writeJSON(w, http.StatusOK, map[string]any{
				"code": 0, "tenant_access_token": "lark-token", "expire": 7200,
			})
		case strings.HasPrefix(r.URL.Path, "/open-apis/im/v1/messages/") &&
			strings.HasSuffix(r.URL.Path, "/reply"):
			if r.Header.Get("Authorization") != "Bearer lark-token" {
				t.Errorf("lark auth = %q", r.Header.Get("Authorization"))
			}
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			replies = append(replies, body)
			mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{"code": 0, "msg": "ok"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer fake.Close()

	env := newTestEnvWithConfig(t, func(cfg *config.Config) {
		cfg.LarkAPIBase = fake.URL
	})
	client := env.client()
	client.register("lark@example.com")
	workspace := client.createWorkspace("Lark Lab", "lark-lab")
	runtime := client.createRuntime(workspace.ID, "本机")
	agent := client.createBoundAgent(workspace.ID, "Mash", runtime.Runtime.ID)
	client.daemonJSON("POST", "/api/daemon/heartbeat", runtime.Token, map[string]any{
		"version": "lark-test", "capabilities": map[string]bool{},
		"adapters": []string{"claude"},
	}, http.StatusOK, nil)
	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title: "Lark 闭环",
		Turns: []createTurnRequest{
			{HolderKind: "member", HolderID: mustMe(t, client).User.ID, Title: "人工"},
		},
	}, nil)

	var channel channelConnectionDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/channels", map[string]any{
		"provider": "lark", "external_team_id": "tenant-1",
		"external_channel_id": "chat-1",
		"default_issue_id":    issue.Issue.ID,
		"default_agent_id":    agent.ID,
		"app_id":              "app-id",
		"app_secret":          "app-secret",
		"verification_token":  "verify-token",
		"encrypt_key":         "encrypt-key",
	}, client.csrf, nil, http.StatusCreated, &channel)

	challengeBody := []byte(`{"type":"url_verification","challenge":"lark-challenge","token":"verify-token"}`)
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	nonce := "nonce-1"
	var challenge map[string]string
	postSigned(t, client.base+"/api/channels/lark/events", map[string]string{
		"X-Lark-Request-Timestamp": timestamp,
		"X-Lark-Request-Nonce":     nonce,
		"X-Lark-Signature":         signLark("encrypt-key", timestamp, nonce, challengeBody),
	}, challengeBody, http.StatusOK, &challenge)
	if challenge["challenge"] != "lark-challenge" {
		t.Fatalf("lark challenge = %+v", challenge)
	}

	eventBody, _ := json.Marshal(map[string]any{
		"schema": "2.0",
		"header": map[string]any{
			"token": "verify-token", "event_type": "im.message.receive_v1",
			"tenant_key": "tenant-1", "event_id": "evt-1",
		},
		"event": map[string]any{
			"sender": map[string]any{"sender_type": "user"},
			"message": map[string]any{
				"message_id": "om-1", "chat_id": "chat-1",
				"message_type": "text",
				"content":      `{"text":"Lark 里请接手"}`,
			},
		},
	})
	postSigned(t, client.base+"/api/channels/lark/events", map[string]string{
		"X-Lark-Request-Timestamp": timestamp,
		"X-Lark-Request-Nonce":     nonce,
		"X-Lark-Signature":         signLark("encrypt-key", timestamp, nonce, eventBody),
	}, eventBody, http.StatusOK, nil)

	var listed invocationsResponse
	client.do("GET", "/api/workspaces/"+workspace.ID+"/invocations?issue_id="+issue.Issue.ID,
		nil, "", nil, http.StatusOK, &listed)
	if len(listed.Invocations) != 1 || listed.Invocations[0].Source != "lark" {
		t.Fatalf("lark invocation = %+v", listed.Invocations)
	}
	claim := client.claimInvocation(runtime.Token)
	client.daemonJSON("POST", "/api/daemon/invocations/"+*claim.InvocationID+"/complete",
		runtime.Token, map[string]any{
			"lease_id": claim.LeaseID,
			"result":   map[string]any{"delivered": "Lark 回答。", "summary": "回答"},
		}, http.StatusOK, nil)
	mu.Lock()
	if len(replies) != 1 || replies[0]["msg_type"] != "text" ||
		!strings.Contains(replies[0]["content"].(string), "Lark 回答。") {
		t.Fatalf("lark reply = %+v", replies)
	}
	mu.Unlock()
}

func signLark(key, timestamp, nonce string, body []byte) string {
	sum := sha256.Sum256([]byte(timestamp + nonce + key + string(body)))
	return hex.EncodeToString(sum[:])
}

func mustMe(t *testing.T, client *apiClient) meResponse {
	t.Helper()
	var me meResponse
	client.do("GET", "/api/me", nil, "", nil, http.StatusOK, &me)
	return me
}
