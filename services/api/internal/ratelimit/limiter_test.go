package ratelimit

import (
	"context"
	"testing"
	"time"
)

func TestMemoryLimiter(t *testing.T) {
	limiter := New(2, 50*time.Millisecond)
	ctx := context.Background()

	for i := 0; i < 2; i++ {
		if ok, _ := limiter.Allow(ctx, "a"); !ok {
			t.Fatal("expected first two calls to pass")
		}
	}
	if ok, _ := limiter.Allow(ctx, "a"); ok {
		t.Fatal("expected third call to be limited")
	}
	if ok, _ := limiter.Allow(ctx, "b"); !ok {
		t.Fatal("different key must have its own bucket")
	}

	time.Sleep(60 * time.Millisecond)
	if ok, _ := limiter.Allow(ctx, "a"); !ok {
		t.Fatal("expected window reset to allow again")
	}
}
