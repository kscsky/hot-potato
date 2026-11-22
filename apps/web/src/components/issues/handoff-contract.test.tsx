import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { HandoffContractPanel } from "./handoff-contract";

describe("HandoffContractPanel", () => {
  it("done 态渲染状态徽章、全部交付物通过机器校验", () => {
    render(
      <HandoffContractPanel
        contract={{
          status: "done",
          effective_status: "done",
          confidence: "high",
          artifacts: [
            {
              path: "docs/ORDER.md",
              kind: "doc",
              description: "设计文档",
              sha256:
                "3fa8c921000000000000000000000000000000000000000000000000000000abcd",
              size: 18637,
              verified: true,
              hash_status: "hashed",
            },
          ],
          checks: [
            {
              name: "go test ./...",
              status: "pass",
              evidence: "42 通过",
              authority: "self",
            },
          ],
        }}
      />,
    );
    expect(screen.getByText("自报 done")).toBeTruthy();
    expect(screen.getByText("机器结论 done")).toBeTruthy();
    expect(screen.getByText("机器校验 1/1")).toBeTruthy();
    expect(screen.getByText("docs/ORDER.md")).toBeTruthy();
    expect(screen.getByText(/sha256 3fa8c9210000/)).toBeTruthy();
    expect(screen.getByText("go test ./...")).toBeTruthy();
    expect(screen.getByText("authority=self")).toBeTruthy();
  });

  it("partial 态标红缺失交付物，机器结论覆盖自报", () => {
    render(
      <HandoffContractPanel
        contract={{
          status: "done",
          effective_status: "partial",
          artifacts: [
            { path: "src/a.go", verified: true },
            { path: "src/missing_test.go", verified: false },
          ],
          checks: [],
        }}
      />,
    );
    expect(screen.getByText("自报 done")).toBeTruthy();
    expect(screen.getByText("机器结论 partial · 1 项交付物缺失")).toBeTruthy();
    expect(screen.getByText("机器校验 1/2")).toBeTruthy();
    expect(screen.getByText("缺失")).toBeTruthy();
  });

  it("大文件跳过哈希时明确标注", () => {
    render(
      <HandoffContractPanel
        contract={{
          status: "done",
          effective_status: "done",
          artifacts: [
            {
              path: "dist/report.pdf",
              size: 320 * 1024 * 1024,
              verified: true,
              hash_status: "skipped",
            },
          ],
          checks: [],
        }}
      />,
    );
    expect(screen.getByText(/跳过哈希（>256MB/)).toBeTruthy();
  });

  it("blocked 态展示 blocked_by", () => {
    render(
      <HandoffContractPanel
        contract={{
          status: "blocked",
          effective_status: "blocked",
          blocked_by: "接口语义未定，需要产品拍板",
          artifacts: [],
          checks: [],
        }}
      />,
    );
    expect(screen.getByText("自报 blocked")).toBeTruthy();
    expect(screen.getByText("接口语义未定，需要产品拍板")).toBeTruthy();
  });

  it("人工验收记录写入契约", () => {
    render(
      <HandoffContractPanel
        contract={{
          status: "done",
          effective_status: "done",
          artifacts: [],
          checks: [],
          review: {
            decision: "approved",
            reviewer: "kscsky",
            decided_at: "2026-11-16T10:32:41+08:00",
            note: "抽查状态机与用例，一致",
          },
        }}
      />,
    );
    expect(screen.getByText("人工验收")).toBeTruthy();
    expect(screen.getByText(/kscsky/)).toBeTruthy();
    expect(screen.getByText(/通过了这一棒/)).toBeTruthy();
    expect(screen.getByText("抽查状态机与用例，一致")).toBeTruthy();
  });
});
