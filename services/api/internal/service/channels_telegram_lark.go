package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/store"
)

const (
	telegramPollLease = 90 * time.Second
	larkTokenSkew     = time.Minute
)

type telegramUser struct {
	ID       int64  `json:"id"`
	IsBot    bool   `json:"is_bot"`
	Username string `json:"username"`
}

type telegramMessage struct {
	MessageID int64  `json:"message_id"`
	Text      string `json:"text"`
	From      *struct {
		ID    int64 `json:"id"`
		IsBot bool  `json:"is_bot"`
	} `json:"from"`
	Chat struct {
		ID   int64  `json:"id"`
		Type string `json:"type"`
	} `json:"chat"`
}

type telegramUpdate struct {
	UpdateID int64            `json:"update_id"`
	Message  *telegramMessage `json:"message"`
}

type telegramEnvelope struct {
	OK          bool            `json:"ok"`
	Result      json.RawMessage `json:"result"`
	Description string          `json:"description"`
}

func (c *Channels) telegramCall(
	ctx context.Context, token, method string, payload any, out any,
) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	base := strings.TrimRight(c.TelegramBase, "/")
	if base == "" {
		base = "https://api.telegram.org"
	}
	req, err := http.NewRequestWithContext(
		ctx, http.MethodPost, base+"/bot"+token+"/"+method, bytes.NewReader(body),
	)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := c.Client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if err != nil {
		return err
	}
	var envelope telegramEnvelope
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return fmt.Errorf("telegram response: %w", err)
	}
	if !envelope.OK {
		return fmt.Errorf("telegram error: %s", envelope.Description)
	}
	if out != nil {
		if err := json.Unmarshal(envelope.Result, out); err != nil {
			return err
		}
	}
	return nil
}

func (c *Channels) telegramGetMe(
	ctx context.Context, token string,
) (telegramUser, error) {
	var bot telegramUser
	err := c.telegramCall(ctx, token, "getMe", map[string]any{}, &bot)
	return bot, err
}

func (c *Channels) telegramSendMessage(
	ctx context.Context, token, chatID, text, replyTo string,
) error {
	payload := map[string]any{"chat_id": chatID, "text": text}
	if replyTo != "" {
		if id, err := strconv.ParseInt(replyTo, 10, 64); err == nil {
			payload["reply_to_message_id"] = id
		}
	}
	return c.telegramCall(ctx, token, "sendMessage", payload, nil)
}

func splitReplyRef(ref string) (string, string) {
	chatID, messageID, found := strings.Cut(ref, ":")
	if !found {
		return "", ""
	}
	return chatID, messageID
}

func (c *Channels) PollTelegramOnce(ctx context.Context) int {
	owner := c.InstanceID
	if owner == "" {
		owner = "channel-poller"
	}
	channels, err := c.Store.ClaimTelegramChannels(
		ctx, c.Store.Pool, owner, telegramPollLease,
	)
	if err != nil {
		return 0
	}
	processed := 0
	for _, channel := range channels {
		renewed, err := c.Store.RenewChannelLease(
			ctx, c.Store.Pool, channel.ID, owner, telegramPollLease,
		)
		if err != nil || !renewed {
			continue
		}
		credentials, err := c.decryptCredentials(channel.Credentials)
		if err != nil || strings.TrimSpace(credentials.BotToken) == "" {
			_ = c.Store.SetChannelError(ctx, c.Store.Pool, channel.ID, "auth_failed: bot_token missing")
			continue
		}
		pollCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		var updates []telegramUpdate
		err = c.telegramCall(pollCtx, credentials.BotToken, "getUpdates", map[string]any{
			"offset": channel.PollOffset, "timeout": 25,
			"allowed_updates": []string{"message"},
		}, &updates)
		cancel()
		if err != nil {
			_ = c.Store.SetChannelError(
				ctx, c.Store.Pool, channel.ID, channelError("upstream_unavailable", err),
			)
			continue
		}
		nextOffset := channel.PollOffset
		for _, update := range updates {
			if update.UpdateID >= nextOffset {
				nextOffset = update.UpdateID + 1
			}
			if update.Message == nil {
				continue
			}
			message := update.Message
			if message.From != nil && message.From.IsBot {
				continue
			}
			if strings.TrimSpace(message.Text) == "" {
				continue
			}
			chatID := strconv.FormatInt(message.Chat.ID, 10)
			if channel.ExternalChannelID != "" && channel.ExternalChannelID != chatID {
				continue
			}
			if channel.DefaultIssueID == nil || channel.DefaultAgentID == nil {
				_ = c.Store.SetChannelError(
					ctx, c.Store.Pool, channel.ID, "misconfigured: default issue or agent missing",
				)
				continue
			}
			channelID := channel.ID
			_, err := c.Invocations.Enqueue(ctx, InvocationRequest{
				WorkspaceID: channel.WorkspaceID, IssueID: *channel.DefaultIssueID,
				AgentID: *channel.DefaultAgentID, Prompt: message.Text,
				Source: "telegram", SourceRef: fmt.Sprintf("tg:%d", update.UpdateID),
				ReplyRef:            fmt.Sprintf("%s:%d", chatID, message.MessageID),
				ChannelConnectionID: &channelID,
			})
			if err != nil {
				_ = c.Store.SetChannelError(
					ctx, c.Store.Pool, channel.ID, channelError("delivery_failed", err),
				)
				continue
			}
			processed++
		}
		if nextOffset > channel.PollOffset {
			_ = c.Store.UpdateChannelPollOffset(
				ctx, c.Store.Pool, channel.ID, nextOffset,
			)
		}
	}
	return processed
}

func (c *Channels) RunTelegram(ctx context.Context, logger *slog.Logger) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
		if processed := c.PollTelegramOnce(ctx); processed > 0 && logger != nil {
			logger.Info("telegram messages processed", "count", processed)
		}
	}
}

type larkToken struct {
	Token     string
	ExpiresAt time.Time
}

type larkTokenResponse struct {
	Code              int    `json:"code"`
	Msg               string `json:"msg"`
	TenantAccessToken string `json:"tenant_access_token"`
	Expire            int    `json:"expire"`
}

func (c *Channels) larkTenantToken(
	ctx context.Context, credentials channelCredentials,
) (string, error) {
	c.larkTokenMu.Lock()
	if token, ok := c.larkTokens[credentials.AppID]; ok &&
		token.ExpiresAt.After(time.Now().Add(larkTokenSkew)) {
		c.larkTokenMu.Unlock()
		return token.Token, nil
	}
	c.larkTokenMu.Unlock()

	body, _ := json.Marshal(map[string]string{
		"app_id": credentials.AppID, "app_secret": credentials.AppSecret,
	})
	base := strings.TrimRight(c.LarkBase, "/")
	if base == "" {
		base = "https://open.larksuite.com"
	}
	req, err := http.NewRequestWithContext(
		ctx, http.MethodPost,
		base+"/open-apis/auth/v3/tenant_access_token/internal",
		bytes.NewReader(body),
	)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := c.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	var parsed larkTokenResponse
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&parsed); err != nil {
		return "", err
	}
	if parsed.Code != 0 || parsed.TenantAccessToken == "" {
		return "", fmt.Errorf("lark token error: %s", parsed.Msg)
	}
	expires := time.Now().Add(time.Duration(parsed.Expire) * time.Second)
	c.larkTokenMu.Lock()
	c.larkTokens[credentials.AppID] = larkToken{Token: parsed.TenantAccessToken, ExpiresAt: expires}
	c.larkTokenMu.Unlock()
	return parsed.TenantAccessToken, nil
}

func (c *Channels) larkSendText(
	ctx context.Context, credentials channelCredentials,
	chatID, text, replyToMessageID string,
) error {
	token, err := c.larkTenantToken(ctx, credentials)
	if err != nil {
		return err
	}
	content, _ := json.Marshal(map[string]string{"text": text})
	base := strings.TrimRight(c.LarkBase, "/")
	if base == "" {
		base = "https://open.larksuite.com"
	}
	var endpoint string
	payload := map[string]any{"msg_type": "text", "content": string(content)}
	if replyToMessageID != "" {
		endpoint = base + "/open-apis/im/v1/messages/" + replyToMessageID + "/reply"
	} else {
		endpoint = base + "/open-apis/im/v1/messages?receive_id_type=chat_id"
		payload["receive_id"] = chatID
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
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
	var result struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&result); err != nil {
		return err
	}
	if result.Code != 0 {
		return fmt.Errorf("lark error: %s", result.Msg)
	}
	return nil
}

type larkEnvelope struct {
	Type      string `json:"type"`
	Challenge string `json:"challenge"`
	Token     string `json:"token"`
	Header    struct {
		Token     string `json:"token"`
		EventType string `json:"event_type"`
		TenantKey string `json:"tenant_key"`
		EventID   string `json:"event_id"`
	} `json:"header"`
	Event struct {
		Message struct {
			MessageID   string `json:"message_id"`
			ChatID      string `json:"chat_id"`
			MessageType string `json:"message_type"`
			Content     string `json:"content"`
			ParentID    string `json:"parent_id"`
		} `json:"message"`
		Sender struct {
			SenderType string `json:"sender_type"`
		} `json:"sender"`
	} `json:"event"`
}

func (c *Channels) HandleLark(
	ctx context.Context, timestamp, nonce, signature string, rawBody []byte,
) (string, error) {
	var envelope larkEnvelope
	if err := json.Unmarshal(rawBody, &envelope); err != nil {
		return "", apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。")
	}
	if envelope.Type == "url_verification" || envelope.Challenge != "" {
		channels, err := c.Store.ListChannelsByProvider(ctx, c.Store.Pool, "lark")
		if err != nil {
			return "", apperr.Cause(err)
		}
		for _, channel := range channels {
			credentials, err := c.decryptCredentials(channel.Credentials)
			if err != nil || credentials.VerificationToken != envelope.Token {
				continue
			}
			if err := verifyLarkSignature(credentials.EncryptKey, timestamp, nonce, signature, rawBody); err != nil {
				return "", err
			}
			return envelope.Challenge, nil
		}
		return "", apperr.New(401, "lark_token_invalid", "Lark verification token 无效。")
	}
	chatID := envelope.Event.Message.ChatID
	channel, err := c.Store.ProviderChannel(
		ctx, c.Store.Pool, "lark", envelope.Header.TenantKey, chatID,
	)
	if err != nil {
		if store.IsNotFound(err) {
			return "", apperr.NotFound("channel_not_found", "找不到 Lark 频道连接")
		}
		return "", apperr.Cause(err)
	}
	credentials, err := c.decryptCredentials(channel.Credentials)
	if err != nil {
		return "", apperr.Internal()
	}
	if envelope.Header.Token != "" && envelope.Header.Token != credentials.VerificationToken {
		return "", apperr.New(401, "lark_token_invalid", "Lark verification token 无效。")
	}
	if err := verifyLarkSignature(credentials.EncryptKey, timestamp, nonce, signature, rawBody); err != nil {
		return "", err
	}
	if envelope.Header.EventType != "im.message.receive_v1" ||
		envelope.Event.Sender.SenderType != "user" {
		return "", nil
	}
	if envelope.Event.Message.MessageType != "text" || channel.DefaultIssueID == nil ||
		channel.DefaultAgentID == nil {
		return "", nil
	}
	var content struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal([]byte(envelope.Event.Message.Content), &content); err != nil {
		return "", nil
	}
	text := strings.TrimSpace(content.Text)
	if text == "" {
		return "", nil
	}
	channelID := channel.ID
	_, err = c.Invocations.Enqueue(ctx, InvocationRequest{
		WorkspaceID: channel.WorkspaceID, IssueID: *channel.DefaultIssueID,
		AgentID: *channel.DefaultAgentID, Prompt: text,
		Source: "lark", SourceRef: envelope.Header.EventID,
		ReplyRef: envelope.Event.Message.MessageID, ChannelConnectionID: &channelID,
	})
	if err != nil {
		return "", err
	}
	return "", nil
}

func verifyLarkSignature(
	encryptKey, timestamp, nonce, signature string, body []byte,
) error {
	if strings.TrimSpace(encryptKey) == "" {
		return nil
	}
	if timestamp == "" || nonce == "" || signature == "" {
		return apperr.New(401, "signature_invalid", "Lark 签名缺失。")
	}
	sum := sha256.Sum256([]byte(timestamp + nonce + encryptKey + string(body)))
	if !strings.EqualFold(signature, hex.EncodeToString(sum[:])) {
		return apperr.New(401, "signature_invalid", "Lark 签名无效。")
	}
	return nil
}

func channelError(kind string, err error) string {
	message := "渠道请求失败。"
	if err != nil {
		message = truncateRunes(err.Error(), 200)
	}
	return kind + ": " + message
}
