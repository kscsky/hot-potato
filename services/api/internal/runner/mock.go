package runner

import (
	"context"
	"fmt"
	"math/rand"
	"strings"
	"sync"
	"time"
)

type MockRunner struct {
	mu      sync.Mutex
	random  *rand.Rand
	minWait time.Duration
	maxWait time.Duration
}

func NewMockRunner(seed *int64) *MockRunner {
	var source rand.Source
	if seed != nil {
		source = rand.NewSource(*seed)
	} else {
		source = rand.NewSource(time.Now().UnixNano())
	}
	return &MockRunner{
		random:  rand.New(source),
		minWait: time.Second,
		maxWait: 3 * time.Second,
	}
}

func (m *MockRunner) Run(ctx context.Context, req Request) (Result, error) {
	wait := m.nextWait()
	timer := time.NewTimer(wait)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return Result{}, ctx.Err()
	case <-timer.C:
	}

	nextBrief := ""
	if req.HasNext {
		context := strings.TrimSpace(req.TurnBrief)
		if context == "" {
			context = "沿着当前上下文继续推进。"
		}
		nextBrief = "基于这份 Mock 交接继续：" + context
	}

	return Result{
		Delivered: fmt.Sprintf("「%s」的 Mock 交付。", req.TurnTitle),
		Summary: fmt.Sprintf(
			"%s 已在 Mock 模式下完成「%s」，产出已附上，等待人工审核。",
			req.AgentName, req.TurnTitle,
		),
		NextBrief:     nextBrief,
		OpenQuestions: []string{},
	}, nil
}

func (m *MockRunner) nextWait() time.Duration {
	m.mu.Lock()
	defer m.mu.Unlock()
	span := m.maxWait - m.minWait
	return m.minWait + time.Duration(m.random.Int63n(int64(span)+1))
}
