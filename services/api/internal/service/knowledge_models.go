package service

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/redact"
	"hotpotato/api/internal/store"
)

type EmbedderResolver interface {
	EmbedderForWorkspace(ctx context.Context, workspaceID string) (Embedder, error)
}

type KnowledgeModelInput struct {
	Provider string `json:"provider"`
	BaseURL  string `json:"base_url"`
	Model    string `json:"model"`
	Dims     int    `json:"dims"`
	APIKey   string `json:"api_key"`
}

type KnowledgeModelTestResult struct {
	OK    bool   `json:"ok"`
	Model string `json:"model"`
	Dims  int    `json:"dims"`
	Error string `json:"error,omitempty"`
}

func normalizeKnowledgeModel(input KnowledgeModelInput) (KnowledgeModelInput, map[string]string) {
	input.Provider = strings.ToLower(strings.TrimSpace(input.Provider))
	input.BaseURL = strings.TrimRight(strings.TrimSpace(input.BaseURL), "/")
	input.Model = strings.TrimSpace(input.Model)
	input.APIKey = strings.TrimSpace(input.APIKey)
	switch input.Provider {
	case "aliyun":
		if input.BaseURL == "" {
			input.BaseURL = "https://dashscope.aliyuncs.com/compatible-mode/v1"
		}
	case "openai":
		if input.BaseURL == "" {
			input.BaseURL = "https://api.openai.com/v1"
		}
	case "custom":
	default:
		input.Provider = "custom"
	}
	fields := map[string]string{}
	parsed, err := url.Parse(input.BaseURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		fields["base_url"] = "请输入有效的 http(s) OpenAI 兼容接口地址。"
	}
	if input.Model == "" || utf8.RuneCountInString(input.Model) > 200 {
		fields["model"] = "模型名称不能为空，且最多 200 个字符。"
	}
	if input.Dims <= 0 || input.Dims > 32768 {
		fields["dims"] = "向量维度必须在 1 到 32768 之间。"
	}
	return input, fields
}

func (k *Knowledge) embedderForProfile(profile domain.KnowledgeModelProfile) (Embedder, error) {
	if k.Box == nil {
		return nil, fmt.Errorf("knowledge model encryption is not configured")
	}
	apiKey, err := k.Box.Decrypt(profile.APIKeyCipher)
	if err != nil {
		return nil, fmt.Errorf("decrypt embedding API key: %w", err)
	}
	return NewOpenAIEmbedder(
		profile.BaseURL, apiKey, profile.Model, profile.Dims, 32, 12*time.Second,
		profile.Provider == "openai",
	), nil
}

func (k *Knowledge) EmbedderForWorkspace(
	ctx context.Context, workspaceID string,
) (Embedder, error) {
	profile, err := k.Store.ActiveKnowledgeModelProfile(ctx, k.Store.Pool, workspaceID)
	if err != nil {
		if store.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return k.embedderForProfile(profile)
}

func (k *Knowledge) EmbedderForProfile(
	ctx context.Context, workspaceID, profileID string,
) (Embedder, error) {
	profile, err := k.Store.KnowledgeModelProfileByID(ctx, k.Store.Pool, workspaceID, profileID)
	if err != nil {
		if store.IsNotFound(err) {
			return nil, apperr.NotFound("embedding_profile_not_found", "找不到模型配置。")
		}
		return nil, apperr.Cause(err)
	}
	return k.embedderForProfile(profile)
}

func (k *Knowledge) TestModel(
	ctx context.Context, input KnowledgeModelInput,
) (KnowledgeModelTestResult, error) {
	input, fields := normalizeKnowledgeModel(input)
	if len(fields) > 0 {
		return KnowledgeModelTestResult{}, apperr.Validation(fields)
	}
	embedder := NewOpenAIEmbedder(
		input.BaseURL, input.APIKey, input.Model, input.Dims, 32, 12*time.Second,
		input.Provider == "openai",
	)
	if err := embedder.Health(ctx); err != nil {
		message := redact.Text(err.Error())
		return KnowledgeModelTestResult{OK: false, Model: input.Model, Dims: input.Dims, Error: message},
			apperr.New(400, "embedding_connection_failed", "模型连接或维度校验失败："+message)
	}
	return KnowledgeModelTestResult{OK: true, Model: input.Model, Dims: input.Dims}, nil
}

func (k *Knowledge) CreateModel(
	ctx context.Context, workspaceID, actorID string, input KnowledgeModelInput,
) (domain.KnowledgeModelProfile, error) {
	input, fields := normalizeKnowledgeModel(input)
	if len(fields) > 0 {
		return domain.KnowledgeModelProfile{}, apperr.Validation(fields)
	}
	if _, err := k.TestModel(ctx, input); err != nil {
		return domain.KnowledgeModelProfile{}, err
	}
	if k.Box == nil {
		return domain.KnowledgeModelProfile{}, apperr.Internal()
	}
	ciphertext, err := k.Box.Encrypt(input.APIKey)
	if err != nil {
		return domain.KnowledgeModelProfile{}, apperr.Internal()
	}
	hint := ""
	if len(input.APIKey) > 0 {
		runes := []rune(input.APIKey)
		start := len(runes) - 4
		if start < 0 {
			start = 0
		}
		hint = string(runes[start:])
	}
	now := time.Now().UTC()
	profile, err := k.Store.CreateKnowledgeModelProfile(ctx, k.Store.Pool, domain.KnowledgeModelProfile{
		WorkspaceID: workspaceID, Provider: input.Provider, BaseURL: input.BaseURL,
		Model: input.Model, Dims: input.Dims, APIKeyCipher: ciphertext,
		APIKeyHint: hint, LastTestedAt: &now,
	}, actorID)
	if err != nil {
		if store.IsUniqueViolation(err) {
			return domain.KnowledgeModelProfile{}, apperr.Conflict(
				"embedding_profile_exists", "相同接口、模型和维度的配置已经存在。",
			)
		}
		return domain.KnowledgeModelProfile{}, apperr.Cause(err)
	}
	profile.APIKeyCipher = ""
	return profile, nil
}

func (k *Knowledge) Models(
	ctx context.Context, workspaceID string,
) ([]domain.KnowledgeModelProfile, error) {
	profiles, err := k.Store.ListKnowledgeModelProfiles(ctx, k.Store.Pool, workspaceID)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	for index := range profiles {
		profiles[index].APIKeyCipher = ""
	}
	return profiles, nil
}

func (k *Knowledge) TestSavedModel(
	ctx context.Context, workspaceID, profileID string,
) (KnowledgeModelTestResult, error) {
	profile, err := k.Store.KnowledgeModelProfileByID(ctx, k.Store.Pool, workspaceID, profileID)
	if err != nil {
		if store.IsNotFound(err) {
			return KnowledgeModelTestResult{}, apperr.NotFound("embedding_profile_not_found", "找不到模型配置。")
		}
		return KnowledgeModelTestResult{}, apperr.Cause(err)
	}
	embedder, err := k.embedderForProfile(profile)
	if err != nil {
		return KnowledgeModelTestResult{}, apperr.Internal()
	}
	testErr := embedder.Health(ctx)
	message := ""
	if testErr != nil {
		message = redact.Text(testErr.Error())
	}
	_ = k.Store.SetKnowledgeModelTestResult(
		ctx, k.Store.Pool, workspaceID, profileID, message, time.Now().UTC(),
	)
	if testErr != nil {
		return KnowledgeModelTestResult{OK: false, Model: profile.Model, Dims: profile.Dims, Error: message},
			apperr.New(400, "embedding_connection_failed", "模型连接失败："+message)
	}
	return KnowledgeModelTestResult{OK: true, Model: profile.Model, Dims: profile.Dims}, nil
}

func (k *Knowledge) DeleteModel(
	ctx context.Context, workspaceID, profileID string,
) error {
	profile, err := k.Store.KnowledgeModelProfileByID(ctx, k.Store.Pool, workspaceID, profileID)
	if err != nil {
		if store.IsNotFound(err) {
			return apperr.NotFound("embedding_profile_not_found", "找不到模型配置。")
		}
		return apperr.Cause(err)
	}
	if profile.Active {
		return apperr.Conflict("embedding_profile_active", "当前使用的配置不能删除；请先启用其他模型。")
	}
	deleted, err := k.Store.DeleteKnowledgeModelProfile(ctx, k.Store.Pool, workspaceID, profileID)
	if err != nil {
		return apperr.Cause(err)
	}
	if !deleted {
		return apperr.NotFound("embedding_profile_not_found", "找不到模型配置。")
	}
	return nil
}
