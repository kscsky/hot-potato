package service

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/store"
)

const slackTimestampWindow = 5 * time.Minute

type Channels struct {
	Store        *store.Store
	Invocations  *Invocations
	Box          *SecretBox
	Client       *http.Client
	SlackAPIBase string
	TelegramBase string
	LarkBase     string
	InstanceID   string
	larkTokenMu  sync.Mutex
	larkTokens   map[string]larkToken
}

func NewChannels(st *store.Store, invocations *Invocations, sessionSecret []byte) *Channels {
	return &Channels{
		Store: st, Invocations: invocations, Box: NewSecretBox(sessionSecret),
		Client:       &http.Client{Timeout: 35 * time.Second},
		SlackAPIBase: "https://slack.com",
		TelegramBase: "https://api.telegram.org",
		LarkBase:     "https://open.larksuite.com",
		larkTokens:   map[string]larkToken{},
	}
}

type channelCredentials struct {
	BotToken          string `json:"bot_token"`
	SigningSecret     string `json:"signing_secret"`
	AppID             string `json:"app_id,omitempty"`
	AppSecret         string `json:"app_secret,omitempty"`
	VerificationToken string `json:"verification_token,omitempty"`
	EncryptKey        string `json:"encrypt_key,omitempty"`
}

type ChannelInput struct {
	Provider          string
	TeamID            string
	ChannelID         string
	DefaultIssueID    string
	DefaultAgentID    string
	BotToken          string
	SigningSecret     string
	AppID             string
	AppSecret         string
	VerificationToken string
	EncryptKey        string
}

type ChannelPatch struct {
	DefaultIssueID    *string
	DefaultAgentID    *string
	Enabled           *bool
	BotToken          *string
	SigningSecret     *string
	AppSecret         *string
	VerificationToken *string
	EncryptKey        *string
}

func (c *Channels) List(
	ctx context.Context, workspaceID string,
) ([]domain.ChannelConnection, error) {
	items, err := c.Store.ListChannelConnections(ctx, c.Store.Pool, workspaceID)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	return items, nil
}

func (c *Channels) Create(
	ctx context.Context, workspaceID, actorID string, input ChannelInput,
) (domain.ChannelConnection, error) {
	provider := strings.ToLower(strings.TrimSpace(input.Provider))
	fields := map[string]string{}
	teamID := strings.TrimSpace(input.TeamID)
	channelID := strings.TrimSpace(input.ChannelID)
	credentials := channelCredentials{
		BotToken:          strings.TrimSpace(input.BotToken),
		SigningSecret:     strings.TrimSpace(input.SigningSecret),
		AppID:             strings.TrimSpace(input.AppID),
		AppSecret:         strings.TrimSpace(input.AppSecret),
		VerificationToken: strings.TrimSpace(input.VerificationToken),
		EncryptKey:        strings.TrimSpace(input.EncryptKey),
	}
	switch provider {
	case "slack":
		if teamID == "" {
			fields["external_team_id"] = "请填写 Slack Team ID。"
		}
		if channelID == "" {
			fields["external_channel_id"] = "请填写 Slack Channel ID。"
		}
		if credentials.BotToken == "" {
			fields["bot_token"] = "请填写 Bot Token。"
		}
		if credentials.SigningSecret == "" {
			fields["signing_secret"] = "请填写 Signing Secret。"
		}
	case "telegram":
		if credentials.BotToken == "" {
			fields["bot_token"] = "请填写 Telegram Bot Token。"
		}
		if teamID == "" && credentials.BotToken != "" {
			bot, err := c.telegramGetMe(ctx, credentials.BotToken)
			if err != nil {
				fields["bot_token"] = "Telegram 拒绝了 Bot Token。"
			} else {
				teamID = bot.Username
			}
		}
		if teamID == "" {
			teamID = "telegram"
		}
	case "lark":
		if teamID == "" {
			fields["external_team_id"] = "请填写 Lark tenant_key。"
		}
		if channelID == "" {
			fields["external_channel_id"] = "请填写 Lark chat_id。"
		}
		if credentials.AppID == "" {
			fields["app_id"] = "请填写 Lark App ID。"
		}
		if credentials.AppSecret == "" {
			fields["app_secret"] = "请填写 Lark App Secret。"
		}
		if credentials.VerificationToken == "" {
			fields["verification_token"] = "请填写 Lark Verification Token。"
		}
	default:
		fields["provider"] = "provider 只能是 slack、telegram 或 lark。"
	}
	issueID, agentID, fieldErr := c.validateMappings(
		ctx, workspaceID, input.DefaultIssueID, input.DefaultAgentID,
	)
	if fieldErr != "" {
		fields[fieldErr] = "该资源不属于当前工作区。"
	}
	if len(fields) > 0 {
		return domain.ChannelConnection{}, apperr.Validation(fields)
	}
	payload, err := json.Marshal(credentials)
	if err != nil {
		return domain.ChannelConnection{}, apperr.Internal()
	}
	encrypted, err := c.Box.Encrypt(string(payload))
	if err != nil {
		return domain.ChannelConnection{}, apperr.Internal()
	}
	channel, err := c.Store.CreateChannelConnection(
		ctx, c.Store.Pool, workspaceID, provider, teamID, channelID,
		issueID, agentID, encrypted, actorID,
	)
	if err != nil {
		if store.IsUniqueViolation(err) {
			return domain.ChannelConnection{}, apperr.Conflict("channel_exists", "这个频道已经连接。")
		}
		return domain.ChannelConnection{}, apperr.Cause(err)
	}
	return channel, nil
}

func (c *Channels) Update(
	ctx context.Context, workspaceID, channelID string, patch ChannelPatch,
) (domain.ChannelConnection, error) {
	existing, err := c.Store.ChannelConnectionByID(ctx, c.Store.Pool, workspaceID, channelID)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.ChannelConnection{}, apperr.NotFound("channel_not_found", "找不到频道连接")
		}
		return domain.ChannelConnection{}, apperr.Cause(err)
	}
	issueID := ""
	if existing.DefaultIssueID != nil {
		issueID = *existing.DefaultIssueID
	}
	if patch.DefaultIssueID != nil {
		issueID = *patch.DefaultIssueID
	}
	agentID := ""
	if existing.DefaultAgentID != nil {
		agentID = *existing.DefaultAgentID
	}
	if patch.DefaultAgentID != nil {
		agentID = *patch.DefaultAgentID
	}
	issuePtr, agentPtr, fieldErr := c.validateMappings(ctx, workspaceID, issueID, agentID)
	if fieldErr != "" {
		return domain.ChannelConnection{}, apperr.Validation(map[string]string{
			fieldErr: "该资源不属于当前工作区。",
		})
	}
	enabled := existing.Enabled
	if patch.Enabled != nil {
		enabled = *patch.Enabled
	}
	encrypted := ""
	if patch.BotToken != nil || patch.SigningSecret != nil || patch.AppSecret != nil ||
		patch.VerificationToken != nil || patch.EncryptKey != nil {
		credentials, err := c.decryptCredentials(existing.Credentials)
		if err != nil {
			return domain.ChannelConnection{}, apperr.Internal()
		}
		if patch.BotToken != nil {
			credentials.BotToken = strings.TrimSpace(*patch.BotToken)
		}
		if patch.SigningSecret != nil {
			credentials.SigningSecret = strings.TrimSpace(*patch.SigningSecret)
		}
		if patch.AppSecret != nil {
			credentials.AppSecret = strings.TrimSpace(*patch.AppSecret)
		}
		if patch.VerificationToken != nil {
			credentials.VerificationToken = strings.TrimSpace(*patch.VerificationToken)
		}
		if patch.EncryptKey != nil {
			credentials.EncryptKey = strings.TrimSpace(*patch.EncryptKey)
		}
		payload, err := json.Marshal(credentials)
		if err != nil {
			return domain.ChannelConnection{}, apperr.Internal()
		}
		encrypted, err = c.Box.Encrypt(string(payload))
		if err != nil {
			return domain.ChannelConnection{}, apperr.Internal()
		}
	}
	updated, err := c.Store.UpdateChannelConnection(
		ctx, c.Store.Pool, workspaceID, channelID, issuePtr, agentPtr, enabled, encrypted,
	)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.ChannelConnection{}, apperr.NotFound("channel_not_found", "找不到频道连接")
		}
		return domain.ChannelConnection{}, apperr.Cause(err)
	}
	return updated, nil
}

func (c *Channels) Delete(ctx context.Context, workspaceID, channelID string) error {
	if err := c.Store.DeleteChannelConnection(ctx, c.Store.Pool, workspaceID, channelID); err != nil {
		return apperr.Cause(err)
	}
	return nil
}

func (c *Channels) Test(ctx context.Context, workspaceID, channelID string) error {
	channel, err := c.Store.ChannelConnectionByID(ctx, c.Store.Pool, workspaceID, channelID)
	if err != nil {
		if store.IsNotFound(err) {
			return apperr.NotFound("channel_not_found", "找不到频道连接")
		}
		return apperr.Cause(err)
	}
	credentials, err := c.decryptCredentials(channel.Credentials)
	if err != nil {
		return apperr.Internal()
	}
	switch channel.Provider {
	case "slack":
		return c.postSlack(ctx, credentials.BotToken, channel.ExternalChannelID, "",
			"Hot Potato 连接测试成功。")
	case "telegram":
		chatID := strings.TrimSpace(channel.ExternalChannelID)
		if chatID == "" {
			return apperr.Conflict("channel_chat_required", "请先在连接里填写 Telegram chat_id。")
		}
		return c.telegramSendMessage(ctx, credentials.BotToken, chatID,
			"Hot Potato 连接测试成功。", "")
	case "lark":
		return c.larkSendText(ctx, credentials, channel.ExternalChannelID,
			"Hot Potato 连接测试成功。", "")
	default:
		return apperr.Validation(map[string]string{"provider": "未知的渠道类型。"})
	}
}

type slackEnvelope struct {
	Type      string `json:"type"`
	Challenge string `json:"challenge"`
	TeamID    string `json:"team_id"`
	Event     struct {
		Type     string `json:"type"`
		Subtype  string `json:"subtype"`
		BotID    string `json:"bot_id"`
		Channel  string `json:"channel"`
		Text     string `json:"text"`
		TS       string `json:"ts"`
		ThreadTS string `json:"thread_ts"`
	} `json:"event"`
}

func (c *Channels) HandleSlack(
	ctx context.Context, timestamp, signature string, rawBody []byte,
) (string, error) {
	var envelope slackEnvelope
	if err := json.Unmarshal(rawBody, &envelope); err != nil {
		return "", apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。")
	}
	channel, err := c.slackChannelForEnvelope(ctx, envelope)
	if err != nil {
		if store.IsNotFound(err) {
			return "", apperr.NotFound("channel_not_found", "找不到频道连接")
		}
		return "", apperr.Cause(err)
	}
	credentials, err := c.decryptCredentials(channel.Credentials)
	if err != nil {
		return "", apperr.Internal()
	}
	if err := verifySlackSignature(credentials.SigningSecret, timestamp, signature, rawBody); err != nil {
		return "", err
	}
	if envelope.Type == "url_verification" {
		return envelope.Challenge, nil
	}
	event := envelope.Event
	if event.Type != "message" || event.BotID != "" ||
		event.Subtype == "bot_message" || strings.TrimSpace(event.Text) == "" {
		return "", nil
	}
	if channel.DefaultIssueID == nil || channel.DefaultAgentID == nil {
		return "", nil
	}
	replyRef := event.ThreadTS
	if replyRef == "" {
		replyRef = event.TS
	}
	channelID := channel.ID
	_, err = c.Invocations.Enqueue(ctx, InvocationRequest{
		WorkspaceID: channel.WorkspaceID, IssueID: *channel.DefaultIssueID,
		AgentID: *channel.DefaultAgentID, Prompt: event.Text,
		Source: "slack", SourceRef: event.TS, ReplyRef: replyRef,
		ChannelConnectionID: &channelID,
	})
	if err != nil {
		return "", err
	}
	return "", nil
}

func (c *Channels) Reply(
	ctx context.Context, invocation domain.Invocation, text string,
) error {
	if (invocation.Source != "slack" && invocation.Source != "telegram" &&
		invocation.Source != "lark") ||
		invocation.ChannelConnectionID == nil || strings.TrimSpace(text) == "" {
		return nil
	}
	channel, err := c.Store.ChannelConnectionByID(
		ctx, c.Store.Pool, invocation.WorkspaceID, *invocation.ChannelConnectionID,
	)
	if err != nil {
		return err
	}
	credentials, err := c.decryptCredentials(channel.Credentials)
	if err != nil {
		return err
	}
	switch channel.Provider {
	case "telegram":
		chatID, messageID := splitReplyRef(invocation.ReplyRef)
		if chatID == "" {
			return nil
		}
		return c.telegramSendMessage(ctx, credentials.BotToken, chatID, text, messageID)
	case "lark":
		if invocation.ReplyRef == "" {
			return nil
		}
		return c.larkSendText(ctx, credentials, channel.ExternalChannelID, text, invocation.ReplyRef)
	default:
		if invocation.ReplyRef == "" {
			return nil
		}
		return c.postSlack(ctx, credentials.BotToken, channel.ExternalChannelID,
			invocation.ReplyRef, text)
	}
}

func (c *Channels) postSlack(
	ctx context.Context, token, channel, threadTS, text string,
) error {
	body, err := json.Marshal(map[string]any{
		"channel": channel, "text": text,
		"thread_ts": threadTS,
	})
	if err != nil {
		return err
	}
	base := strings.TrimRight(c.SlackAPIBase, "/")
	if base == "" {
		base = "https://slack.com"
	}
	req, err := http.NewRequestWithContext(
		ctx, http.MethodPost, base+"/api/chat.postMessage", bytes.NewReader(body),
	)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.Client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 64*1024))
	if err != nil {
		return err
	}
	var result struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return fmt.Errorf("slack response: %w", err)
	}
	if !result.OK {
		return fmt.Errorf("slack error: %s", result.Error)
	}
	return nil
}

func (c *Channels) slackChannelForEnvelope(
	ctx context.Context, envelope slackEnvelope,
) (domain.ChannelConnection, error) {
	if envelope.Event.Channel != "" {
		return c.Store.SlackChannel(ctx, c.Store.Pool, envelope.TeamID, envelope.Event.Channel)
	}
	return c.Store.SlackChannelByTeam(ctx, c.Store.Pool, envelope.TeamID)
}

func (c *Channels) decryptCredentials(encrypted string) (channelCredentials, error) {
	plain, err := c.Box.Decrypt(encrypted)
	if err != nil {
		return channelCredentials{}, err
	}
	var credentials channelCredentials
	if err := json.Unmarshal([]byte(plain), &credentials); err != nil {
		return channelCredentials{}, err
	}
	return credentials, nil
}

func (c *Channels) validateMappings(
	ctx context.Context, workspaceID, issueID, agentID string,
) (*string, *string, string) {
	var issuePtr, agentPtr *string
	if strings.TrimSpace(issueID) != "" {
		if _, err := c.Store.IssueByID(ctx, c.Store.Pool, workspaceID, issueID); err != nil {
			return nil, nil, "default_issue_id"
		}
		value := issueID
		issuePtr = &value
	}
	if strings.TrimSpace(agentID) != "" {
		agent, err := c.Store.AgentByID(ctx, c.Store.Pool, workspaceID, agentID)
		if err != nil || !agent.Enabled {
			return nil, nil, "default_agent_id"
		}
		value := agentID
		agentPtr = &value
	}
	return issuePtr, agentPtr, ""
}

func verifySlackSignature(
	signingSecret, timestamp, signature string, rawBody []byte,
) error {
	parsed, err := strconv.ParseInt(strings.TrimSpace(timestamp), 10, 64)
	if err != nil {
		return apperr.New(401, "slack_signature_invalid", "Slack 签名无效。")
	}
	signedAt := time.Unix(parsed, 0)
	if time.Since(signedAt) > slackTimestampWindow || time.Until(signedAt) > slackTimestampWindow {
		return apperr.New(401, "slack_signature_invalid", "Slack 签名无效。")
	}
	mac := hmac.New(sha256.New, []byte(signingSecret))
	mac.Write([]byte("v0:" + timestamp + ":"))
	mac.Write(rawBody)
	provided := strings.TrimPrefix(strings.TrimSpace(signature), "v0=")
	decoded, err := hex.DecodeString(provided)
	if err != nil || !hmac.Equal(decoded, mac.Sum(nil)) {
		return apperr.New(401, "slack_signature_invalid", "Slack 签名无效。")
	}
	return nil
}
