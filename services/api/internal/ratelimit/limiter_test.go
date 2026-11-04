package ratelimit

import (
	"testing"
	"time"
)

func TestLimiter(t *testing.T) {
	limiter := New(2, 50*time.Millisecond)

	if !limiter.Allow("a") || !limiter.Allow("a") {
		t.Fatal("expected first two calls to pass")
	}
	if limiter.Allow("a") {
		t.Fatal("expected third call to be limited")
	}
	if !limiter.Allow("b") {
		t.Fatal("different key must have its own bucket")
	}

	time.Sleep(60 * time.Millisecond)
	if !limiter.Allow("a") {
		t.Fatal("expected window reset to allow again")
	}
}
