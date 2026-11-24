import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import type { IssueDetail } from "@/lib/api/types";
import { CurrentTurnPanel } from "./current-turn-panel";

function completedDetail(nextBrief: string): IssueDetail {
  return {
    issue: {
      status: "done",
      created_by: "user-1",
      repository_branch: null,
    },
    turns: [],
    current_turn_id: null,
    latest_handoff: {
      summary: "竞品速览已完成。",
      next_brief: nextBrief,
    },
  } as unknown as IssueDetail;
}

describe("CurrentTurnPanel completed handoff", () => {
  it("uses the shared next-brief presentation and preserves bullet items", () => {
    const detail = completedDetail(
      [
        "- 无仓库写入权限；本次未落盘，仅完成内容与证据整理。",
        "- 获得权限后，重建 docs/competitive-landscape.md。",
        "- 风险声明：未验证的竞品能力不得写成确定事实。",
      ].join("\n"),
    );
    render(
      <CurrentTurnPanel
        slug="spud-lab"
        detail={detail}
        role="owner"
        userId="user-1"
        onRefresh={vi.fn()}
        onViewDiff={vi.fn()}
      />,
    );

    expect(screen.getByText("下一棒说明")).toBeInTheDocument();
    expect(screen.queryByText("后续说明")).toBeNull();
    expect(screen.getAllByRole("listitem")).toHaveLength(3);
    expect(
      screen.getByText(/重建 docs\/competitive-landscape\.md/),
    ).toBeInTheDocument();
  });
});
