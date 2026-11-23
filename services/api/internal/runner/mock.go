package runner

import (
	"context"
	"fmt"
	"math/rand"
	"strings"
	"sync"
	"time"

	"hotpotato/api/internal/service"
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
		OpenQuestions: mockOpenQuestions(req),
		Contract:      mockContract(req),
	}, nil
}

// mockContract 是一套完整的 handoff v2 fixture：交付物、多来源检查、置信度、
// 机器结论一应俱全，与真实适配器的产出结构对齐。没有它，dev 与 e2e 里验收
// 向导、交付物校验徽章等面板永远只渲染空态，UI 回归测试覆盖不到有数据的情形。
func mockContract(req Request) service.HandoffContract {
	artifact := func(path, kind, description, sha256 string, size int64) service.HandoffArtifact {
		return service.HandoffArtifact{
			Path: path, Kind: kind, Description: description,
			SHA256: sha256, Size: size, Verified: true, HashStatus: "hashed",
		}
	}
	contract := service.HandoffContract{
		Status:     "done",
		Confidence: "high",
		Delivered:  fmt.Sprintf("「%s」的 Mock 交付。", req.TurnTitle),
		Artifacts: []service.HandoffArtifact{
			artifact("docs/mock-delivery-note.md", "doc",
				"本棒交付说明（mock fixture）",
				"3b7a9c1e5f0248d6a9c3e7b105f8d2a4c6e8091327b4d5f6a8c0e1f2a3b4c5d6", 2048),
			artifact("out/mock-report.json", "data",
				"结构化执行报告（mock fixture）",
				"91af2c4e6b8d0f1a3c5e7b9d2f4a6c8e0b1d3f5a7c9e2b4d6f8a0c1e3b5d7f9a", 1365),
			artifact("src/mock-change.ts", "code",
				"示例代码改动（mock fixture）",
				"c4d6e8f0a2b4c6d8e0f2a4b6c8d0e2f4a6b8c0d2e4f6a8b0c2d4e6f8a0b2c4d6", 4210),
		},
		ProcessFiles: []service.HandoffArtifact{
			{
				Path: "tools/mock-collect.py", Kind: "script",
				Description: "采集脚本（mock fixture），模型误报为交付物后被自动归入",
				SHA256:      "a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5c6d7e8f90a1",
				Size:        876, Verified: true, HashStatus: "hashed", Reclassified: true,
			},
			{
				Path: "out/mock-intermediate.json", Kind: "asset",
				Description: "中间数据（mock fixture），留档不参与验收",
				SHA256:      "f0e1d2c3b4a5968778695a4b3c2d1e0ff0e1d2c3b4a5968778695a4b3c2d1e0ff0",
				Size:        1204, Verified: true, HashStatus: "hashed",
			},
		},
		Checks: []service.HandoffCheck{
			{
				Name: "交付物声明完整性", Status: "pass", Authority: "self",
				Evidence: "模型自检：3 项交付物均已登记且描述齐全（mock fixture）。",
			},
			{
				Name: "契约字段归一化", Status: "pass", Authority: "daemon", ReRunnable: true,
				Evidence: "路径去重、枚举收敛、长度截断均通过（mock fixture）。",
			},
			{
				Name: "人工复核", Status: "skip", Authority: "reviewer",
				Evidence: "等待审核人在验收向导中确认。",
			},
		},
	}
	contract.DeriveEffectiveStatus()
	return contract
}

func mockOpenQuestions(req Request) []string {
	return []string{
		fmt.Sprintf("「%s」的验收口径以哪份检查为准（mock fixture）？", req.TurnTitle),
		"是否需要把本次交付同步给下一棒作为必读上下文（mock fixture）？",
	}
}

func (m *MockRunner) nextWait() time.Duration {
	m.mu.Lock()
	defer m.mu.Unlock()
	span := m.maxWait - m.minWait
	return m.minWait + time.Duration(m.random.Int63n(int64(span)+1))
}
