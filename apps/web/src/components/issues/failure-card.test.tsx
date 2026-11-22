import type { ComponentProps } from "react";
import { fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { Artifact, Run, RunEvent, Turn } from "@/lib/api/types";
import { RunFailureCard } from "./failure-card";

const { useIssueArtifactsMock, useRunEventsMock } = vi.hoisted(() => ({
  useIssueArtifactsMock: vi.fn(),
  useRunEventsMock: vi.fn(),
}));

vi.mock("@/lib/hooks/platform", () => ({
  useIssueArtifacts: useIssueArtifactsMock,
}));
vi.mock("@/lib/hooks/workspace-data", () => ({
  useRunEvents: useRunEventsMock,
}));

function artifactsReturn(artifacts: Artifact[]) {
  return { data: { artifacts }, isPending: false } as unknown as ReturnType<
    typeof import("@/lib/hooks/platform").useIssueArtifacts
  >;
}

function eventsReturn(events: RunEvent[]) {
  return { data: { events }, isPending: false } as unknown as ReturnType<
    typeof import("@/lib/hooks/workspace-data").useRunEvents
  >;
}

function makeRun(overrides: Partial<Run> = {}): Run {
  return {
    id: "run-12345678-abcd",
    issue_id: "issue-1",
    turn_id: "turn-1",
    agent_id: "agent-1",
    runtime_id: "runtime-1",
    runtime_name: "本机",
    status: "failed",
    attempt: 1,
    max_attempts: 1,
    error_code: "cli_exit",
    error_message: "agent CLI exited with a non-zero status: exit code 1",
    sandbox_kind: "none",
    sandbox_ref: "",
    input_tokens: 0,
    output_tokens: 0,
    cache_read_tokens: 0,
    cost_usd: 0,
    tool_calls: 7,
    repository_branch: "",
    repository_baseline: "",
    repository_head: "",
    resume_mode: "",
    retry_context: {},
    created_at: "2026-11-20T06:00:00Z",
    started_at: "2026-11-20T06:00:00Z",
    finished_at: "2026-11-20T06:04:12Z",
    ...overrides,
  } as Run;
}

function makeProps(run: Run): ComponentProps<typeof RunFailureCard> {
  return {
    slug: "spud-lab",
    issueId: "issue-1",
    turn: {
      id: "turn-1",
      position: 1,
      holder_kind: "agent",
      holder_id: "agent-1",
      holder_label: "dhs",
    } as Turn,
    run,
    onRetry: vi.fn(),
    pending: null,
    onReassign: vi.fn(),
    onEditIssue: vi.fn(),
  };
}

beforeEach(() => {
  useIssueArtifactsMock.mockReturnValue(artifactsReturn([]));
  useRunEventsMock.mockReturnValue(eventsReturn([]));
});

describe("RunFailureCard", () => {
  it("基础设施故障：展示分类徽章、定性块与从断点继续", () => {
    const props = makeProps(
      makeRun({ failure_class: "infra", failure_subtype: "网关错误 502" }),
    );
    render(<RunFailureCard {...props} />);
    expect(screen.getByText("这一棒中断了 · 不是模型的问题")).toBeTruthy();
    expect(screen.getByText("基础设施故障 · 网关错误 502")).toBeTruthy();
    expect(screen.getByText("为什么是「基础设施故障」")).toBeTruthy();
    expect(screen.getByText("从断点继续")).toBeTruthy();
    expect(screen.getByText("换一个智能体跑")).toBeTruthy();

    fireEvent.click(screen.getByText("从断点继续"));
    expect(props.onRetry).toHaveBeenCalledWith(true);
    fireEvent.click(screen.getByText("换一个智能体跑"));
    expect(props.onReassign).toHaveBeenCalled();
  });

  it("结果解析失败：提示不自动重试，展示原始输出留档", () => {
    makeProps(
      makeRun({
        failure_class: "parse",
        failure_subtype: "输出缺少交接契约",
        failure_excerpt: "模型直接结束了对话，没有 HANDOFF_RESULT",
      }),
    );
    render(
      <RunFailureCard
        {...makeProps(
          makeRun({
            failure_class: "parse",
            failure_subtype: "输出缺少交接契约",
            failure_excerpt: "模型直接结束了对话，没有 HANDOFF_RESULT",
          }),
        )}
      />,
    );
    expect(screen.getByText("模型跑完了，但交回来的东西没法用")).toBeTruthy();
    expect(screen.getByText("不自动重试")).toBeTruthy();
    expect(screen.getAllByText(/HANDOFF_RESULT/).length).toBeGreaterThan(0);
    expect(screen.getByText("原样重跑这一棒")).toBeTruthy();
  });

  it("超时：出路指向基于现状继续", () => {
    const run = makeRun({
      failure_class: "timeout",
      failure_subtype: "执行超时",
    });
    const props = makeProps(run);
    render(<RunFailureCard {...props} />);
    expect(screen.getByText("跑了很久没收敛，被超时保护终止")).toBeTruthy();
    fireEvent.click(screen.getByText("基于现状继续"));
    expect(props.onRetry).toHaveBeenCalledWith(true);
    fireEvent.click(screen.getByText("拆小这一棒再跑"));
    expect(props.onEditIssue).toHaveBeenCalled();
  });

  it("有重试事件时渲染自动重试时间线", () => {
    const run = makeRun({
      failure_class: "infra",
      failure_subtype: "网关错误 502",
    });
    useRunEventsMock.mockReturnValue(
      eventsReturn([
        {
          id: 1,
          seq: 1,
          kind: "retry",
          content: "网关错误 502，30 秒后自动重试（第 1/2 次）",
          payload: {
            attempt: 1,
            max_attempts: 2,
            backoff_seconds: 30,
            failure_class: "infra",
            failure_subtype: "网关错误 502",
          },
          created_at: "2026-11-20T06:02:33Z",
        },
      ] as RunEvent[]),
    );
    render(<RunFailureCard {...makeProps(run)} />);
    expect(screen.getByText("自动重试 · 指数退避")).toBeTruthy();
    expect(screen.getByText("退避 30s")).toBeTruthy();
    expect(screen.getByText("尝试 2")).toBeTruthy();
    expect(screen.getByText("已自动重试 1/2 次")).toBeTruthy();
  });

  it("旧数据没有分类时走兜底文案", () => {
    render(<RunFailureCard {...makeProps(makeRun())} />);
    expect(screen.getByText("这一棒执行失败")).toBeTruthy();
    expect(screen.getByText(/exit code 1/)).toBeTruthy();
  });

  it("留档产物存在时提供产物下载链接", () => {
    useIssueArtifactsMock.mockReturnValue(
      artifactsReturn([
        {
          id: "art-1",
          run_id: "run-12345678-abcd",
          issue_id: "issue-1",
          kind: "failure",
          name: "raw-output.txt",
          mime_type: "text/plain",
          size_bytes: 412,
          sha256: "abc",
          external_url: "",
          created_at: "2026-11-20T06:05:00Z",
        },
      ] as Artifact[]),
    );
    render(
      <RunFailureCard
        {...makeProps(
          makeRun({
            failure_class: "parse",
            failure_subtype: "输出缺少交接契约",
            failure_excerpt: "原始输出摘要",
          }),
        )}
      />,
    );
    expect(screen.getByText(/raw-output.txt · 412 字节/)).toBeTruthy();
    const download = screen.getByText("下载");
    expect(download.getAttribute("href")).toContain(
      "/artifacts/art-1/download",
    );
  });
});
