package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"hotpotato/api/internal/redact"
)

type Embedder interface {
	Model() string
	Dimensions() int
	Embed(ctx context.Context, texts []string) ([][]float32, error)
	Health(ctx context.Context) error
}

type OpenAIEmbedder struct {
	BaseURL        string
	APIKey         string
	ModelName      string
	Dims           int
	BatchSize      int
	Timeout        time.Duration
	SendDimensions bool
	HTTPClient     *http.Client
}

func NewOpenAIEmbedder(
	baseURL, apiKey, model string, dims, batchSize int,
	timeout time.Duration, sendDimensions bool,
) *OpenAIEmbedder {
	if batchSize <= 0 {
		batchSize = 32
	}
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &OpenAIEmbedder{
		BaseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		APIKey:  strings.TrimSpace(apiKey), ModelName: model, Dims: dims,
		BatchSize: batchSize, Timeout: timeout, SendDimensions: sendDimensions,
		HTTPClient: &http.Client{Timeout: timeout},
	}
}

func (e *OpenAIEmbedder) Model() string   { return e.ModelName }
func (e *OpenAIEmbedder) Dimensions() int { return e.Dims }
func (e *OpenAIEmbedder) Health(ctx context.Context) error {
	_, err := e.Embed(ctx, []string{"health"})
	return err
}

type openAIEmbeddingRequest struct {
	Model          string   `json:"model"`
	Input          []string `json:"input"`
	Dimensions     int      `json:"dimensions,omitempty"`
	EncodingFormat string   `json:"encoding_format,omitempty"`
}

type openAIEmbeddingResponse struct {
	Data []struct {
		Index     int       `json:"index"`
		Embedding []float32 `json:"embedding"`
	} `json:"data"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (e *OpenAIEmbedder) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	if len(texts) == 0 {
		return [][]float32{}, nil
	}
	if e.BaseURL == "" || e.ModelName == "" || e.Dims <= 0 {
		return nil, fmt.Errorf("embedding provider is not configured")
	}
	vectors := make([][]float32, 0, len(texts))
	for start := 0; start < len(texts); start += e.BatchSize {
		end := start + e.BatchSize
		if end > len(texts) {
			end = len(texts)
		}
		batch := make([]string, 0, end-start)
		for _, text := range texts[start:end] {
			batch = append(batch, redact.Text(text))
		}
		batchVectors, err := e.embedBatch(ctx, batch)
		if err != nil {
			return nil, err
		}
		vectors = append(vectors, batchVectors...)
	}
	if len(vectors) != len(texts) {
		return nil, fmt.Errorf("embedding provider returned %d vectors for %d inputs", len(vectors), len(texts))
	}
	return vectors, nil
}

func (e *OpenAIEmbedder) embedBatch(ctx context.Context, texts []string) ([][]float32, error) {
	request := openAIEmbeddingRequest{Model: e.ModelName, Input: texts}
	if e.SendDimensions {
		request.Dimensions = e.Dims
	}
	payload, _ := json.Marshal(request)
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Duration(attempt) * 200 * time.Millisecond):
			}
		}
		reqCtx, cancel := context.WithTimeout(ctx, e.Timeout)
		req, err := http.NewRequestWithContext(
			reqCtx, http.MethodPost, e.BaseURL+"/embeddings", bytes.NewReader(payload),
		)
		if err != nil {
			cancel()
			lastErr = err
			continue
		}
		req.Header.Set("Content-Type", "application/json")
		if e.APIKey != "" {
			req.Header.Set("Authorization", "Bearer "+e.APIKey)
		}
		res, err := e.HTTPClient.Do(req)
		if err != nil {
			cancel()
			lastErr = err
			continue
		}
		raw, readErr := io.ReadAll(io.LimitReader(res.Body, 8<<20))
		_ = res.Body.Close()
		cancel()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500 {
			lastErr = fmt.Errorf("embedding provider status %d", res.StatusCode)
			continue
		}
		var parsed openAIEmbeddingResponse
		if err := json.Unmarshal(raw, &parsed); err != nil {
			lastErr = err
			continue
		}
		if res.StatusCode >= 400 || parsed.Error != nil {
			message := "embedding provider rejected request"
			if parsed.Error != nil && parsed.Error.Message != "" {
				message = parsed.Error.Message
			}
			return nil, fmt.Errorf("%s (status %d)", message, res.StatusCode)
		}
		if len(parsed.Data) != len(texts) {
			lastErr = fmt.Errorf("embedding provider returned %d items", len(parsed.Data))
			continue
		}
		sort.Slice(parsed.Data, func(i, j int) bool {
			return parsed.Data[i].Index < parsed.Data[j].Index
		})
		vectors := make([][]float32, 0, len(texts))
		for _, item := range parsed.Data {
			if len(item.Embedding) != e.Dims {
				lastErr = fmt.Errorf(
					"embedding dimensions %d do not match configured %d",
					len(item.Embedding), e.Dims,
				)
				vectors = nil
				break
			}
			vectors = append(vectors, item.Embedding)
		}
		if vectors != nil {
			return vectors, nil
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("embedding provider failed")
	}
	return nil, lastErr
}
