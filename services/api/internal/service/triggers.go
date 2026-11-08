package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/store"
)

const triggerTimestampWindow = 5 * time.Minute

type TriggerEndpoints struct {
	Store       *store.Store
	Invocations *Invocations
	Box         *SecretBox
}

func NewTriggerEndpoints(st *store.Store, invocations *Invocations, sessionSecret []byte) *TriggerEndpoints {
	return &TriggerEndpoints{
		Store: st, Invocations: invocations, Box: NewSecretBox(sessionSecret),
	}
}

type TriggerEndpointInput struct {
	Name           string
	IssueID        string
	AgentID        string
	PromptTemplate string
}

type TriggerEndpointPatch struct {
	Name           *string
	PromptTemplate *string
	Enabled        *bool
}

func (t *TriggerEndpoints) List(
	ctx context.Context, workspaceID string,
) ([]domain.TriggerEndpoint, error) {
	items, err := t.Store.ListTriggerEndpoints(ctx, t.Store.Pool, workspaceID)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	return items, nil
}

func (t *TriggerEndpoints) Get(
	ctx context.Context, workspaceID, endpointID string,
) (domain.TriggerEndpoint, error) {
	endpoint, err := t.Store.TriggerEndpointByID(ctx, t.Store.Pool, workspaceID, endpointID)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.TriggerEndpoint{}, apperr.NotFound("trigger_not_found", "找不到触发端点")
		}
		return domain.TriggerEndpoint{}, apperr.Cause(err)
	}
	return endpoint, nil
}

func (t *TriggerEndpoints) Create(
	ctx context.Context, workspaceID, actorID string, input TriggerEndpointInput,
) (domain.TriggerEndpoint, string, error) {
	name, template, fields, err := t.normalize(input.Name, input.PromptTemplate)
	if err != nil {
		return domain.TriggerEndpoint{}, "", err
	}
	if _, err := t.Store.IssueByID(ctx, t.Store.Pool, workspaceID, input.IssueID); err != nil {
		if store.IsNotFound(err) {
			fields["issue_id"] = "请选择当前工作区的任务。"
		} else {
			return domain.TriggerEndpoint{}, "", apperr.Cause(err)
		}
	}
	if err := ensureEnabledAgent(ctx, t.Store, workspaceID, input.AgentID); err != nil {
		fields["agent_id"] = "请选择当前工作区启用的智能体。"
	}
	if len(fields) > 0 {
		return domain.TriggerEndpoint{}, "", apperr.Validation(fields)
	}
	raw, err := randomHex(32)
	if err != nil {
		return domain.TriggerEndpoint{}, "", apperr.Internal()
	}
	token := "hp_tr_" + raw
	encrypted, err := t.Box.Encrypt(token)
	if err != nil {
		return domain.TriggerEndpoint{}, "", apperr.Internal()
	}
	prefix := token
	if len(prefix) > 12 {
		prefix = prefix[:12] + "…"
	}
	endpoint, err := t.Store.CreateTriggerEndpoint(
		ctx, t.Store.Pool, workspaceID, input.IssueID, input.AgentID,
		name, encrypted, prefix, template, actorID,
	)
	if err != nil {
		return domain.TriggerEndpoint{}, "", apperr.Cause(err)
	}
	endpoint.Secret = ""
	return endpoint, token, nil
}

func (t *TriggerEndpoints) Update(
	ctx context.Context, workspaceID, endpointID string, patch TriggerEndpointPatch,
) (domain.TriggerEndpoint, error) {
	existing, err := t.Get(ctx, workspaceID, endpointID)
	if err != nil {
		return domain.TriggerEndpoint{}, err
	}
	if existing.RevokedAt != nil {
		return domain.TriggerEndpoint{}, apperr.Conflict("trigger_revoked", "触发端点已撤销。")
	}
	name := existing.Name
	if patch.Name != nil {
		name = *patch.Name
	}
	template := existing.PromptTemplate
	if patch.PromptTemplate != nil {
		template = *patch.PromptTemplate
	}
	name, template, fields, err := t.normalize(name, template)
	if err != nil {
		return domain.TriggerEndpoint{}, err
	}
	if len(fields) > 0 {
		return domain.TriggerEndpoint{}, apperr.Validation(fields)
	}
	enabled := existing.Enabled
	if patch.Enabled != nil {
		enabled = *patch.Enabled
	}
	updated, err := t.Store.UpdateTriggerEndpoint(
		ctx, t.Store.Pool, workspaceID, endpointID, name, template, enabled,
	)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.TriggerEndpoint{}, apperr.NotFound("trigger_not_found", "找不到触发端点")
		}
		return domain.TriggerEndpoint{}, apperr.Cause(err)
	}
	return updated, nil
}

func (t *TriggerEndpoints) Revoke(
	ctx context.Context, workspaceID, endpointID string,
) error {
	if _, err := t.Get(ctx, workspaceID, endpointID); err != nil {
		return err
	}
	if err := t.Store.RevokeTriggerEndpoint(ctx, t.Store.Pool, workspaceID, endpointID); err != nil {
		return apperr.Cause(err)
	}
	return nil
}

func (t *TriggerEndpoints) Trigger(
	ctx context.Context, endpointID, timestamp, signature string,
	rawBody []byte, text, idempotencyKey string,
) (domain.Invocation, error) {
	endpoint, err := t.Store.TriggerEndpointForDelivery(ctx, t.Store.Pool, endpointID)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.Invocation{}, apperr.NotFound("trigger_not_found", "找不到触发端点")
		}
		return domain.Invocation{}, apperr.Cause(err)
	}
	if endpoint.RevokedAt != nil || !endpoint.Enabled {
		return domain.Invocation{}, apperr.NotFound("trigger_not_found", "找不到触发端点")
	}
	secret, err := t.Box.Decrypt(endpoint.Secret)
	if err != nil {
		return domain.Invocation{}, apperr.Internal()
	}
	if err := verifyTriggerSignature(secret, timestamp, signature, rawBody); err != nil {
		return domain.Invocation{}, err
	}
	text = strings.TrimSpace(text)
	if text == "" || utf8.RuneCountInString(text) > 20000 {
		return domain.Invocation{}, apperr.Validation(map[string]string{
			"text": "触发内容不能为空，且最多 20000 个字符。",
		})
	}
	prompt := text
	if strings.TrimSpace(endpoint.PromptTemplate) != "" {
		prompt = strings.ReplaceAll(endpoint.PromptTemplate, "{{text}}", text)
		if prompt == endpoint.PromptTemplate {
			prompt = endpoint.PromptTemplate + "\n\n" + text
		}
	}
	sourceRef := strings.TrimSpace(idempotencyKey)
	endpointIDValue := endpoint.ID
	invocation, err := t.Invocations.Enqueue(ctx, InvocationRequest{
		WorkspaceID: endpoint.WorkspaceID, IssueID: endpoint.IssueID,
		AgentID: endpoint.AgentID, Prompt: prompt, Source: "webhook",
		SourceRef: sourceRef, TriggerEndpointID: &endpointIDValue,
	})
	if err != nil {
		return domain.Invocation{}, err
	}
	return invocation, nil
}

func verifyTriggerSignature(secret, timestamp, signature string, rawBody []byte) error {
	parsed, err := strconv.ParseInt(strings.TrimSpace(timestamp), 10, 64)
	if err != nil {
		return apperr.New(401, "trigger_signature_invalid", "签名或时间戳无效。")
	}
	signedAt := time.Unix(parsed, 0)
	if time.Since(signedAt) > triggerTimestampWindow || time.Until(signedAt) > triggerTimestampWindow {
		return apperr.New(401, "trigger_expired", "请求时间戳超出允许窗口。")
	}
	signature = strings.TrimSpace(signature)
	signature = strings.TrimPrefix(signature, "v1=")
	provided, err := hex.DecodeString(signature)
	if err != nil {
		return apperr.New(401, "trigger_signature_invalid", "签名或时间戳无效。")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp))
	mac.Write([]byte("."))
	mac.Write(rawBody)
	if !hmac.Equal(provided, mac.Sum(nil)) {
		return apperr.New(401, "trigger_signature_invalid", "签名或时间戳无效。")
	}
	return nil
}

func (t *TriggerEndpoints) normalize(name, template string) (string, string, map[string]string, error) {
	name = strings.TrimSpace(name)
	template = strings.TrimSpace(template)
	fields := map[string]string{}
	if name == "" {
		fields["name"] = "请填写名称。"
	} else if utf8.RuneCountInString(name) > 80 {
		fields["name"] = "名称最多 80 个字符。"
	}
	if utf8.RuneCountInString(template) > 4000 {
		fields["prompt_template"] = "模板最多 4000 个字符。"
	}
	return name, template, fields, nil
}

func ensureEnabledAgent(ctx context.Context, st *store.Store, workspaceID, agentID string) error {
	agent, err := st.AgentByID(ctx, st.Pool, workspaceID, agentID)
	if err != nil {
		if store.IsNotFound(err) {
			return apperr.NotFound("agent_not_found", "找不到智能体")
		}
		return err
	}
	if !agent.Enabled {
		return apperr.Conflict("agent_disabled", "智能体已停用。")
	}
	return nil
}
