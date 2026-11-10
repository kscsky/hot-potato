package httpapi

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

func signTrigger(secret, timestamp string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp))
	mac.Write([]byte("."))
	mac.Write(body)
	return "v1=" + hex.EncodeToString(mac.Sum(nil))
}

func signSlack(secret, timestamp string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("v0:" + timestamp + ":"))
	mac.Write(body)
	return "v0=" + hex.EncodeToString(mac.Sum(nil))
}

func TestInvocationsFromCommentsTriggersAndSlack(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	me := client.register("invocations@example.com")
	workspace := client.createWorkspace("Invocation Lab", "invocation-lab")
	runtime := client.createRuntime(workspace.ID, "本机")
	agent := client.createBoundAgent(workspace.ID, "Mash", runtime.Runtime.ID)
	client.daemonJSON("POST", "/api/daemon/heartbeat", runtime.Token, map[string]any{
		"version": "test-invocation", "capabilities": map[string]bool{},
		"adapters": []string{"claude"},
	}, http.StatusOK, nil)

	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title: "调用实验",
		Turns: []createTurnRequest{
			{HolderKind: "member", HolderID: me.User.ID, Title: "人工"},
		},
	}, nil)

	var comment commentDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+"/comments",
		map[string]any{"body": "@Mash 请总结一下当前状态"}, client.csrf, nil,
		http.StatusCreated, &comment)
	if len(comment.Invocations) != 1 || comment.Invocations[0].AgentID != agent.ID {
		t.Fatalf("comment invocations = %+v warnings = %+v",
			comment.Invocations, comment.MentionWarnings)
	}

	var claim daemonClaimResponse
	client.daemonJSON("GET", "/api/daemon/runs/claim?wait=1s", runtime.Token,
		nil, http.StatusOK, &claim)
	if claim.Mode != "invocation" || claim.InvocationID == nil {
		t.Fatalf("claim = %+v", claim)
	}
	if claim.Agent.AdapterID != "claude" || !strings.Contains(claim.Prompt, "请总结") {
		t.Fatalf("claim adapter/prompt = %q / %q", claim.Agent.AdapterID, claim.Prompt)
	}
	if claim.TriggerComment == nil ||
		strings.TrimSpace(claim.TriggerComment.Author) == "" ||
		!strings.Contains(claim.TriggerComment.Body, "@Mash") {
		t.Fatalf("trigger comment = %+v", claim.TriggerComment)
	}
	client.daemonJSON("POST",
		"/api/daemon/invocations/"+*claim.InvocationID+"/complete", runtime.Token,
		map[string]any{
			"lease_id": claim.LeaseID,
			"result": map[string]any{
				"delivered": "当前路线已进入等待审核。",
				"summary":   "状态总结",
			},
		}, http.StatusOK, nil)

	var done invocationDTO
	client.do("GET", "/api/workspaces/"+workspace.ID+"/invocations/"+*claim.InvocationID,
		nil, "", nil, http.StatusOK, &done)
	if done.Status != "done" || done.ResultCommentID == nil {
		t.Fatalf("completed invocation = %+v", done)
	}

	var trigger createTriggerResponse
	client.do("POST", "/api/workspaces/"+workspace.ID+"/trigger-endpoints",
		map[string]any{
			"name": "外部告警", "issue_id": issue.Issue.ID, "agent_id": agent.ID,
			"prompt_template": "处理告警：{{text}}",
		}, client.csrf, nil, http.StatusCreated, &trigger)
	if trigger.Token == "" || trigger.Endpoint.TokenPrefix == "" {
		t.Fatalf("trigger create = %+v", trigger)
	}

	payload := []byte(`{"text":"磁盘告警","idempotency_key":"delivery-1"}`)
	timestamp := time.Now().Unix()
	var accepted struct {
		InvocationID string `json:"invocation_id"`
		Status       string `json:"status"`
	}
	postSigned(t, client.base+"/api/triggers/"+trigger.Endpoint.ID,
		map[string]string{
			"X-HotPotato-Timestamp": strconv.FormatInt(timestamp, 10),
			"X-HotPotato-Signature": signTrigger(trigger.Token, strconv.FormatInt(timestamp, 10), payload),
		}, payload, http.StatusAccepted, &accepted)
	if accepted.InvocationID == "" || accepted.Status != "queued" {
		t.Fatalf("trigger accepted = %+v", accepted)
	}
	var repeated struct {
		InvocationID string `json:"invocation_id"`
	}
	postSigned(t, client.base+"/api/triggers/"+trigger.Endpoint.ID,
		map[string]string{
			"X-HotPotato-Timestamp": strconv.FormatInt(timestamp, 10),
			"X-HotPotato-Signature": signTrigger(trigger.Token, strconv.FormatInt(timestamp, 10), payload),
		}, payload, http.StatusAccepted, &repeated)
	if repeated.InvocationID != accepted.InvocationID {
		t.Fatalf("idempotency = %q vs %q", repeated.InvocationID, accepted.InvocationID)
	}

	var cancelled invocationDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/invocations/"+
		accepted.InvocationID+"/cancel", nil, client.csrf, nil, http.StatusOK, &cancelled)
	if cancelled.Status != "cancelled" {
		t.Fatalf("cancelled invocation = %+v", cancelled)
	}
	client.do("POST", "/api/workspaces/"+workspace.ID+"/invocations/"+
		accepted.InvocationID+"/cancel", nil, client.csrf, nil, http.StatusConflict, nil)

	bad := []byte(`{"text":"bad"}`)
	postSigned(t, client.base+"/api/triggers/"+trigger.Endpoint.ID,
		map[string]string{
			"X-HotPotato-Timestamp": strconv.FormatInt(timestamp, 10),
			"X-HotPotato-Signature": signTrigger("wrong", strconv.FormatInt(timestamp, 10), bad),
		}, bad, http.StatusUnauthorized, nil)

	var channel channelConnectionDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/channels",
		map[string]any{
			"provider": "slack", "external_team_id": "T1",
			"external_channel_id": "C1",
			"default_issue_id":    issue.Issue.ID,
			"default_agent_id":    agent.ID,
			"bot_token":           "xoxb-test",
			"signing_secret":      "slack-secret",
		}, client.csrf, nil, http.StatusCreated, &channel)
	if channel.ExternalChannelID != "C1" {
		t.Fatalf("channel = %+v", channel)
	}

	slackBody, _ := json.Marshal(map[string]any{
		"type": "url_verification", "challenge": "challenge-1", "team_id": "T1",
	})
	var challenge map[string]string
	postSigned(t, client.base+"/api/channels/slack/events", map[string]string{
		"X-Slack-Request-Timestamp": strconv.FormatInt(timestamp, 10),
		"X-Slack-Signature":         signSlack("slack-secret", strconv.FormatInt(timestamp, 10), slackBody),
	}, slackBody, http.StatusOK, &challenge)
	if challenge["challenge"] != "challenge-1" {
		t.Fatalf("slack challenge = %+v", challenge)
	}

	slackEvent, _ := json.Marshal(map[string]any{
		"type": "event_callback", "team_id": "T1",
		"event": map[string]any{
			"type": "message", "channel": "C1",
			"text": "Slack 里的问题", "ts": "1700000000.000100",
		},
	})
	postSigned(t, client.base+"/api/channels/slack/events", map[string]string{
		"X-Slack-Request-Timestamp": strconv.FormatInt(timestamp, 10),
		"X-Slack-Signature":         signSlack("slack-secret", strconv.FormatInt(timestamp, 10), slackEvent),
	}, slackEvent, http.StatusOK, nil)

	var listed invocationsResponse
	client.do("GET", "/api/workspaces/"+workspace.ID+"/invocations?issue_id="+issue.Issue.ID,
		nil, "", nil, http.StatusOK, &listed)
	if len(listed.Invocations) < 3 {
		t.Fatalf("invocation list = %+v", listed.Invocations)
	}
	var slackInvocation *invocationDTO
	for index := range listed.Invocations {
		if listed.Invocations[index].Source == "slack" {
			slackInvocation = &listed.Invocations[index]
		}
	}
	if slackInvocation == nil || slackInvocation.Prompt != "Slack 里的问题" {
		t.Fatalf("slack invocation = %+v", slackInvocation)
	}
}

func postSigned(
	t *testing.T, url string, headers map[string]string,
	payload []byte, wantStatus int, out any,
) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != wantStatus {
		t.Fatalf("POST %s status = %d, want %d, body = %s",
			url, res.StatusCode, wantStatus, raw)
	}
	if out != nil {
		var envelope testEnvelope
		if err := json.Unmarshal(raw, &envelope); err != nil {
			t.Fatalf("decode %s %s: %v", url, raw, err)
		}
		data := envelope.Data
		if len(data) == 0 {
			data = raw
		}
		if err := json.Unmarshal(data, out); err != nil {
			t.Fatalf("decode data %s %s: %v", url, data, err)
		}
	}
}
