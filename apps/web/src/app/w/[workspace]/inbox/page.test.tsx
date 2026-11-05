import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { InboxItem } from "@/lib/api/types";
import InboxPage from "./page";

const { useInboxMock, useParamsMock } = vi.hoisted(() => ({
  useInboxMock: vi.fn(),
  useParamsMock: vi.fn(),
}));

vi.mock("next/navigation", () => ({ useParams: useParamsMock }));
vi.mock("@/lib/hooks/collaboration", () => ({ useInbox: useInboxMock }));

function inboxItem(overrides: Partial<InboxItem>): InboxItem {
  return {
    kind: "review",
    issue_id: "i1",
    issue_title: "发布最终稿",
    turn_id: "t1",
    turn_title: "复核",
    position: 2,
    state: "review",
    holder_kind: "agent",
    holder_label: "Mash",
    updated_at: "2026-11-04T08:00:00Z",
    ...overrides,
  };
}

beforeEach(() => {
  useParamsMock.mockReturnValue({ workspace: "spud-lab" });
  useInboxMock.mockReset();
});

describe("InboxPage", () => {
  it("groups actionable items into their own sections with counts", () => {
    useInboxMock.mockReturnValue({
      data: {
        counts: { review: 1, mine: 1, failed: 1, offline: 1 },
        items: [
          inboxItem({}),
          inboxItem({
            kind: "mine",
            issue_id: "i2",
            issue_title: "轮到我处理",
            turn_id: "t2",
            holder_kind: "member",
            holder_label: "Ada",
          }),
          inboxItem({
            kind: "failed",
            issue_id: "i3",
            issue_title: "失败的运行",
            turn_id: "t3",
            waiting_reason: "agent_failed",
          }),
          inboxItem({
            kind: "offline",
            issue_id: "i4",
            issue_title: "机器离线",
            turn_id: "t4",
            waiting_reason: "runtime_offline",
          }),
        ],
      },
      isPending: false,
      isError: false,
      refetch: vi.fn(),
    });

    render(<InboxPage />);

    expect(
      screen.getByRole("heading", { level: 2, name: "待我审核" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("heading", { level: 2, name: "轮到我" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("heading", { level: 2, name: "需要处理" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("heading", { level: 2, name: "运行时离线" }),
    ).toBeInTheDocument();

    expect(screen.getByText("待我审核 1")).toBeInTheDocument();
    expect(screen.getByText("轮到我 1")).toBeInTheDocument();
    expect(screen.getByText("需要处理 1")).toBeInTheDocument();
    expect(screen.getByText("运行时离线 1")).toBeInTheDocument();

    for (const title of [
      "发布最终稿",
      "轮到我处理",
      "失败的运行",
      "机器离线",
    ]) {
      expect(screen.getByText(title)).toBeInTheDocument();
    }
    expect(screen.getByText("智能体连续失败")).toBeInTheDocument();
    expect(screen.getAllByText("运行时离线").length).toBeGreaterThanOrEqual(2);

    expect(screen.getByRole("link", { name: /发布最终稿/ })).toHaveAttribute(
      "href",
      "/w/spud-lab/issues/i1",
    );
  });

  it("shows an explicit empty state for every section", () => {
    useInboxMock.mockReturnValue({
      data: {
        counts: { review: 0, mine: 0, failed: 0, offline: 0 },
        items: [],
      },
      isPending: false,
      isError: false,
      refetch: vi.fn(),
    });

    render(<InboxPage />);

    expect(screen.getAllByText("这里暂时是空的。")).toHaveLength(4);
  });

  it("offers a retry when loading fails", () => {
    const refetch = vi.fn();
    useInboxMock.mockReturnValue({
      data: undefined,
      isPending: false,
      isError: true,
      refetch,
    });

    render(<InboxPage />);

    expect(screen.getByText("Inbox 加载失败。")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "重试" })).toBeInTheDocument();
  });
});
