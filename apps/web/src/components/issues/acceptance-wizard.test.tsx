import type { ComponentProps } from "react";
import { fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { Artifact } from "@/lib/api/types";
import { AcceptanceWizard } from "./acceptance-wizard";

const { useIssueArtifactsMock } = vi.hoisted(() => ({
  useIssueArtifactsMock: vi.fn(),
}));

vi.mock("@/lib/hooks/platform", () => ({
  useIssueArtifacts: useIssueArtifactsMock,
}));

function archivedArtifacts(artifacts: Artifact[]) {
  return {
    data: { artifacts },
    isPending: false,
  } as unknown as ReturnType<
    typeof import("@/lib/hooks/platform").useIssueArtifacts
  >;
}

function makeProps(): ComponentProps<typeof AcceptanceWizard> {
  return {
    slug: "spud-lab",
    issueId: "issue-1",
    handoff: {
      id: "handoff-1",
      turn_id: "turn-1",
      author_kind: "agent",
      author_id: "agent-1",
      summary: "完成发布脚本。",
      next_brief: "下一棒执行发布。",
      open_questions: [],
      created_at: "2026-11-18T10:00:00Z",
      contract: {
        status: "done",
        effective_status: "done",
        artifacts: [
          {
            path: "artifacts/smoke-report.md",
            kind: "doc",
            verified: true,
            sha256: "abc123",
            hash_status: "hashed",
          },
        ],
        checks: [
          {
            name: "pnpm test",
            status: "pass",
            evidence: "exit 0",
            authority: "daemon",
          },
          {
            name: "体验检查",
            status: "pass",
            evidence: "模型认为符合预期",
            authority: "self",
          },
        ],
      },
    },
    position: 2,
    isLastTurn: false,
    hasRepository: true,
    canApprove: true,
    confirming: false,
    approving: false,
    acceptingCode: false,
    onStartApproval: vi.fn(),
    onCancelApproval: vi.fn(),
    onApprove: vi.fn(),
    onAcceptCode: vi.fn(),
    onViewDiff: vi.fn(),
  };
}

describe("AcceptanceWizard", () => {
  beforeEach(() => {
    useIssueArtifactsMock.mockReturnValue(archivedArtifacts([]));
  });

  it("按交付物、检查来源、两个决定逐步展示，并独立接受代码", () => {
    const props = makeProps();
    render(<AcceptanceWizard {...props} />);

    expect(screen.getByText("artifacts/smoke-report.md")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "批准交接" })).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "下一步：检查" }));
    expect(screen.getByText("平台 / 人工核验")).toBeTruthy();
    expect(screen.getByText("pnpm test")).toBeTruthy();
    expect(screen.getByText("模型自检")).toBeTruthy();
    expect(screen.getByText("体验检查")).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "下一步：验收决定" }));
    fireEvent.click(screen.getByRole("button", { name: "接受代码" }));
    expect(props.onAcceptCode).toHaveBeenCalledOnce();
    expect(props.onApprove).not.toHaveBeenCalled();
    expect(props.onStartApproval).not.toHaveBeenCalled();

    fireEvent.click(screen.getByRole("button", { name: "批准交接" }));
    expect(props.onStartApproval).toHaveBeenCalledOnce();
    expect(props.onApprove).not.toHaveBeenCalled();
  });

  it("交付物缺失时禁止批准，但仍可检查代码", () => {
    const props = makeProps();
    props.handoff.contract!.artifacts = [
      { path: "src/missing.go", verified: false },
    ];
    render(<AcceptanceWizard {...props} />);

    fireEvent.click(screen.getByRole("button", { name: "验收决定" }));
    expect(
      screen.getByRole("button", { name: "批准交接（1 项缺失）" }),
    ).toBeDisabled();
    expect(screen.getByRole("button", { name: "接受代码" })).toBeEnabled();
  });

  it("没有平台检查时明确显示空态，不把模型自检算作机检", () => {
    const props = makeProps();
    props.handoff.contract!.checks = [
      { name: "模型检查", status: "pass", authority: "self" },
    ];
    render(<AcceptanceWizard {...props} />);

    fireEvent.click(screen.getByRole("button", { name: "检查" }));
    expect(screen.getByText("暂无记录")).toBeTruthy();
    expect(screen.getByText(/这一棒还没有平台机检/)).toBeTruthy();
    expect(screen.getByText("模型检查")).toBeTruthy();
  });

  it("非代码任务不显示代码验收动作", () => {
    const props = makeProps();
    props.hasRepository = false;
    render(<AcceptanceWizard {...props} />);

    fireEvent.click(screen.getByRole("button", { name: "验收决定" }));
    expect(screen.queryByRole("button", { name: "接受代码" })).toBeNull();
    expect(screen.getByRole("button", { name: "批准交接" })).toBeEnabled();
  });

  it("已归档交付物可预览下载，未归档的标注不可预览", () => {
    const file = {
      id: "artifact-1",
      run_id: "run-1",
      issue_id: "issue-1",
      kind: "file",
      name: "artifacts/smoke-report.md",
      mime_type: "text/markdown",
      size_bytes: 128,
      sha256: "abc123",
      external_url: "",
      created_at: "2026-11-18T10:00:00Z",
    } as Artifact;
    useIssueArtifactsMock.mockReturnValue(archivedArtifacts([file]));
    const props = makeProps();
    props.handoff.contract!.artifacts = [
      { path: "artifacts/smoke-report.md", verified: true, sha256: "abc123" },
      { path: "out/old-report.md", verified: true, sha256: "def456" },
    ];
    render(<AcceptanceWizard {...props} />);

    expect(
      screen.getByRole("button", { name: "预览 artifacts/smoke-report.md" }),
    ).toBeTruthy();
    expect(screen.getByRole("link", { name: "下载" })).toBeTruthy();
    expect(screen.getByText("未归档")).toBeTruthy();
  });

  it("过程文件单独折叠展示，自动归入有横幅提示", () => {
    const props = makeProps();
    props.handoff.contract!.process_files = [
      {
        path: "tools/collect.py",
        kind: "script",
        verified: true,
        reclassified: true,
      },
      { path: "out/intermediate.json", kind: "asset", verified: true },
    ];
    render(<AcceptanceWizard {...props} />);

    expect(screen.getByText(/模型申报了 2 个交付物/)).toBeTruthy();
    expect(screen.getByText(/1\s*个按规则自动归入过程文件/)).toBeTruthy();
    expect(screen.getByText(/过程文件 · 2 个/)).toBeTruthy();
    // 过程文件不参与机器核验计数：核验徽章只算交付物
    expect(screen.getByText("机器核验 1 / 1")).toBeTruthy();
    // 折叠区域里的过程文件在 DOM 中，但不混入交付物分组
    expect(screen.getByText("tools/collect.py")).toBeTruthy();
    expect(screen.getByText("out/intermediate.json")).toBeTruthy();
  });

  it("过程文件可人工提为交付物，验收后不再显示提升入口", () => {
    const props = makeProps();
    props.onPromoteArtifact = vi.fn();
    props.handoff.contract!.process_files = [
      { path: "tools/collect.py", kind: "script", verified: true },
    ];
    const { rerender } = render(<AcceptanceWizard {...props} />);

    fireEvent.click(screen.getByRole("button", { name: "提为交付物" }));
    expect(props.onPromoteArtifact).toHaveBeenCalledWith("tools/collect.py");

    props.handoff = { ...props.handoff, accepted_at: "2026-11-18T11:00:00Z" };
    rerender(<AcceptanceWizard {...props} />);
    expect(screen.queryByRole("button", { name: "提为交付物" })).toBeNull();
  });

  it("没有提升回调时不显示提升按钮", () => {
    const props = makeProps();
    props.handoff.contract!.process_files = [
      { path: "tools/collect.py", kind: "script", verified: true },
    ];
    render(<AcceptanceWizard {...props} />);
    expect(screen.queryByRole("button", { name: "提为交付物" })).toBeNull();
  });
});
