import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { HandoffContractPanel } from "./handoff-contract";

describe("HandoffContractPanel", () => {
  it("done 态渲染状态徽章、全部交付物通过机器校验", () => {
    render(
      <HandoffContractPanel
        contract={{
          status: "done",
          confidence: "high",
          artifacts: [
            {
              path: "docs/ORDER.md",
              kind: "doc",
              description: "设计文档",
              sha256: "3fa8c921000000000000000000000000000000000000000000000000000000abcd",
              size: 18637,
              verified: true,
            },
          ],
          checks: [{ name: "go test ./...", status: "pass", evidence: "42 通过" }],
        }}
      />,
    );
    expect(screen.getByText("done · 自报完成")).toBeTruthy();
    expect(screen.getByText("机器校验 1/1")).toBeTruthy();
    expect(screen.getByText("docs/ORDER.md")).toBeTruthy();
    expect(screen.getByText(/sha256 3fa8c9210000/)).toBeTruthy();
    expect(screen.getByText("go test ./...")).toBeTruthy();
  });

  it("partial 态标红缺失交付物", () => {
    render(
      <HandoffContractPanel
        contract={{
          status: "partial",
          artifacts: [
            { path: "src/a.go", verified: true },
            { path: "src/missing_test.go", verified: false },
          ],
          checks: [],
        }}
      />,
    );
    expect(screen.getByText("partial · 部分完成")).toBeTruthy();
    expect(screen.getByText("机器校验 1/2")).toBeTruthy();
    expect(screen.getByText("✗ 缺失")).toBeTruthy();
  });

  it("blocked 态展示 blocked_by", () => {
    render(
      <HandoffContractPanel
        contract={{
          status: "blocked",
          blocked_by: "接口语义未定，需要产品拍板",
          artifacts: [],
          checks: [],
        }}
      />,
    );
    expect(screen.getByText("blocked · 卡住")).toBeTruthy();
    expect(screen.getByText("接口语义未定，需要产品拍板")).toBeTruthy();
  });
});
