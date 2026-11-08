package service

import (
	"context"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestEmbeddingProviderLive(t *testing.T) {
	baseURL := strings.TrimSpace(os.Getenv("TEST_EMBEDDING_BASE_URL"))
	apiKey := strings.TrimSpace(os.Getenv("TEST_EMBEDDING_API_KEY"))
	model := strings.TrimSpace(os.Getenv("TEST_EMBEDDING_MODEL"))
	dims, _ := strconv.Atoi(os.Getenv("TEST_EMBEDDING_DIMENSIONS"))
	if baseURL == "" || apiKey == "" || model == "" || dims <= 0 {
		t.Skip("TEST_EMBEDDING_BASE_URL/API_KEY/MODEL/DIMENSIONS are not set")
	}
	sendDimensions := strings.EqualFold(os.Getenv("TEST_EMBEDDING_SEND_DIMENSIONS"), "true")
	embedder := NewOpenAIEmbedder(
		baseURL, apiKey, model, dims, 8, 30*time.Second, sendDimensions,
	)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := embedder.Health(ctx); err != nil {
		t.Fatalf("embedding health: %v", err)
	}
	vectors, err := embedder.Embed(ctx, []string{
		"上线前必须先运行数据库迁移并检查健康探针",
		"发布之前需要执行数据库升级和探活检查",
		"报销发票需要填写成本中心",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(vectors) != 3 || len(vectors[0]) != dims {
		t.Fatalf("vectors = %d x %d, want 3 x %d", len(vectors), len(vectors[0]), dims)
	}
	semantic := cosine(vectors[0], vectors[1])
	unrelated := cosine(vectors[0], vectors[2])
	if semantic <= unrelated {
		t.Fatalf("semantic similarity %.4f <= unrelated %.4f", semantic, unrelated)
	}
}
