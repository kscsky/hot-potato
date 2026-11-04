package adapter

import (
	"context"
	"fmt"
	"time"
)

type FakeAdapter struct {
	Delay time.Duration
	Fail  bool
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
	return Result{
		Delivered: fmt.Sprintf("「%s」的模拟交付。", inv.TurnTitle),
		Summary: fmt.Sprintf(
			"%s 在模拟执行环境中完成了「%s」，产出可供人工审核。",
			inv.AgentName, inv.TurnTitle,
		),
		NextBrief:     nextBrief,
		OpenQuestions: []string{},
	}, nil
}
