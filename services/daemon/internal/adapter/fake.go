package adapter

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type FakeAdapter struct {
	Delay time.Duration
	Fail  bool
	// WithArtifact 开启后模拟一次真实交付：写出文件并按 handoff v2 契约声明，
	// 供交付物归档与预览链路做端到端验证。
	WithArtifact bool
}

func NewFakeAdapter() *FakeAdapter {
	return &FakeAdapter{Delay: 400 * time.Millisecond}
}

func (f *FakeAdapter) Name() string {
	return "fake"
}

func (f *FakeAdapter) Run(
	ctx context.Context,
	inv Invocation,
	emit func(Event) error,
) (Result, error) {
	if err := emit(Event{Kind: "status", Content: "模拟执行器已启动"}); err != nil {
		return Result{}, err
	}
	if err := emit(Event{Kind: "stdout", Content: "读取任务与上一棒交接……"}); err != nil {
		return Result{}, err
	}
	delay := f.Delay
	if delay <= 0 {
		delay = 200 * time.Millisecond
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return Result{}, ctx.Err()
	case <-timer.C:
	}
	if err := emit(Event{Kind: "stdout", Content: "检查工作目录并整理本棒产出……"}); err != nil {
		return Result{}, err
	}
	if f.Fail {
		return Result{}, fmt.Errorf("模拟适配器按配置失败")
	}
	nextBrief := ""
	if inv.HasNext {
		nextBrief = "基于这份模拟交接继续推进，保持上下文完整。"
		if err := emit(Event{Kind: "stdout", Content: "生成本棒交接与下一棒说明……"}); err != nil {
			return Result{}, err
		}
	}
	result := Result{
		Delivered: fmt.Sprintf("「%s」的模拟交付。", inv.TurnTitle),
		Summary: fmt.Sprintf(
			"%s 在模拟执行环境中完成了「%s」，产出可供人工审核。",
			inv.AgentName, inv.TurnTitle,
		),
		NextBrief:     nextBrief,
		OpenQuestions: []string{},
	}
	if f.WithArtifact && strings.TrimSpace(inv.WorkDir) != "" {
		relPath := "out/fake-deliverable.md"
		content := fmt.Sprintf(
			"# 模拟交付物\n\n任务：%s\n\n本文件由 fake 适配器生成，用于验证交付物归档与预览。\n",
			inv.TurnTitle,
		)
		fullPath := filepath.Join(inv.WorkDir, filepath.FromSlash(relPath))
		if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err == nil {
			if err := os.WriteFile(fullPath, []byte(content), 0o644); err == nil {
				result.Artifacts = []ArtifactDraft{{
					Path: relPath, Kind: "doc",
					Description: "fake 适配器生成的模拟交付物",
				}}
				_ = emit(Event{Kind: "status", Content: "已写出模拟交付物 out/fake-deliverable.md"})
			}
		}
		// 同时产出一份过程文件，验证「脚本/中间数据自动归入过程文件」的展示链路。
		processPath := "out/fake-collect.py"
		processFull := filepath.Join(inv.WorkDir, filepath.FromSlash(processPath))
		if err := os.WriteFile(processFull, []byte("# fake 适配器生成的模拟过程脚本\n"), 0o644); err == nil {
			result.ProcessFiles = append(result.ProcessFiles, ArtifactDraft{
				Path: processPath, Kind: "script",
				Description: "fake 适配器生成的模拟过程脚本",
			})
		}
	}
	normalizeContract(&result)
	verifyArtifacts(&result, inv.WorkDir)
	return result, nil
}
