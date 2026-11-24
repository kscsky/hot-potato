import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { apiFetch } from "@/lib/api/client";
import type { IssueDetail, Turn } from "@/lib/api/types";
import { CurrentTurnPanel } from "./current-turn-panel";

vi.mock("@/lib/api/client", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/lib/api/client")>();
  return { ...actual, apiFetch: vi.fn() };
});

const apiFetchMock = vi.mocked(apiFetch);

beforeEach(() => {
  apiFetchMock.mockReset();
});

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

describe("CurrentTurnPanel fresh retry", () => {
  it("失败运行记录缺失时也必须确认并勾选", async () => {
    const turn = {
      id: "turn-1",
      position: 1,
      state: "waiting",
      waiting_reason: "agent_failed",
      holder_kind: "agent",
      holder_id: "agent-1",
      holder_label: "dhs",
      brief: "完成任务",
    } as Turn;
    const detail = {
      issue: {
        id: "issue-1",
        status: "active",
        created_by: "user-1",
        repository_branch: null,
      },
      turns: [turn],
      current_turn_id: turn.id,
      latest_run: null,
      latest_handoff: null,
    } as unknown as IssueDetail;
    const queryClient = new QueryClient({
      defaultOptions: { queries: { retry: false, staleTime: Infinity } },
    });
    queryClient.setQueryData(["agents", "spud-lab"], { agents: [] });
    queryClient.setQueryData(["members", "spud-lab"], { members: [] });
    apiFetchMock.mockResolvedValue(detail);

    render(
      <QueryClientProvider client={queryClient}>
        <CurrentTurnPanel
          slug="spud-lab"
          detail={detail}
          role="owner"
          userId="user-1"
          onRefresh={vi.fn()}
          onViewDiff={vi.fn()}
        />
      </QueryClientProvider>,
    );

    fireEvent.click(screen.getByRole("button", { name: "全新重试" }));
    expect(apiFetchMock).not.toHaveBeenCalled();
    const confirm = screen.getByRole("button", {
      name: "清空运行目录并重试",
    });
    expect(confirm).toBeDisabled();

    fireEvent.click(screen.getByRole("checkbox"));
    fireEvent.click(confirm);
    await waitFor(() =>
      expect(apiFetchMock).toHaveBeenCalledWith(
        "/api/workspaces/spud-lab/issues/issue-1/turns/turn-1/retry",
        { method: "POST", body: { resume: false, note: "" } },
      ),
    );
  });
});
