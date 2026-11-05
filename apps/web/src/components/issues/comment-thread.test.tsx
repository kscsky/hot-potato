import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { Comment } from "@/lib/api/types";
import { CommentThread } from "./comment-thread";

const { useCommentsMock, apiFetchMock } = vi.hoisted(() => ({
  useCommentsMock: vi.fn(),
  apiFetchMock: vi.fn(),
}));

vi.mock("@/lib/hooks/collaboration", () => ({
  useComments: useCommentsMock,
}));

vi.mock("@/lib/api/client", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/lib/api/client")>();
  return { ...actual, apiFetch: apiFetchMock };
});

function comment(overrides: Partial<Comment>): Comment {
  return {
    id: "c1",
    issue_id: "i1",
    author_kind: "user",
    author_id: "u1",
    author_label: "Ada",
    author_color: "potato",
    body: "第一条评论",
    created_at: "2026-11-04T08:00:00Z",
    edited_at: null,
    deleted_at: null,
    ...overrides,
  };
}

function renderThread(role = "member", comments: Comment[] = [comment({})]) {
  useCommentsMock.mockReturnValue({
    data: { comments, next_before: null },
    isPending: false,
    isError: false,
    refetch: vi.fn(),
  });
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const invalidate = vi.spyOn(client, "invalidateQueries");
  const view = render(
    <QueryClientProvider client={client}>
      <CommentThread
        slug="spud-lab"
        issueId="i1"
        userId="u1"
        role={role}
        active
      />
    </QueryClientProvider>,
  );
  return { ...view, client, invalidate };
}

beforeEach(() => {
  useCommentsMock.mockReset();
  apiFetchMock.mockReset();
});

describe("CommentThread", () => {
  it("shows edit and delete for the author's own comment", () => {
    renderThread("member");

    expect(screen.getByText("第一条评论")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "编辑" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "删除" })).toBeInTheDocument();
  });

  it("hides edit for others and lets managers delete them", () => {
    const other = comment({ id: "c2", author_id: "u2", author_label: "Mash" });

    const { unmount } = renderThread("member", [other]);
    expect(
      screen.queryByRole("button", { name: "编辑" }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "删除" }),
    ).not.toBeInTheDocument();
    unmount();

    renderThread("owner", [other]);
    expect(
      screen.queryByRole("button", { name: "编辑" }),
    ).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "删除" })).toBeInTheDocument();
  });

  it("renders system comments without author actions", () => {
    renderThread("owner", [
      comment({ author_kind: "system", author_id: "", author_label: "" }),
    ]);

    expect(screen.getAllByText("系统").length).toBeGreaterThanOrEqual(1);
    expect(
      screen.queryByRole("button", { name: "编辑" }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "删除" }),
    ).not.toBeInTheDocument();
  });

  it("posts a trimmed comment and refreshes the timeline", async () => {
    const user = userEvent.setup();
    apiFetchMock.mockResolvedValue(comment({ id: "c3" }));
    const { invalidate } = renderThread();

    await user.type(screen.getByLabelText("评论正文"), "  补充上下文  ");
    await user.click(screen.getByRole("button", { name: "发表评论" }));

    await waitFor(() => {
      expect(apiFetchMock).toHaveBeenCalledWith(
        "/api/workspaces/spud-lab/issues/i1/comments",
        { method: "POST", body: { body: "补充上下文" } },
      );
    });
    expect(invalidate).toHaveBeenCalledWith({
      queryKey: ["comments", "spud-lab", "i1"],
    });
    expect(screen.getByLabelText("评论正文")).toHaveValue("");
  });

  it("keeps the body and reports a failed send", async () => {
    const user = userEvent.setup();
    apiFetchMock.mockRejectedValue(new Error("network"));
    renderThread();

    await user.type(screen.getByLabelText("评论正文"), "会失败的评论");
    await user.click(screen.getByRole("button", { name: "发表评论" }));

    expect(await screen.findByText("发送失败，请重试。")).toBeInTheDocument();
    expect(screen.getByLabelText("评论正文")).toHaveValue("会失败的评论");
  });

  it("disables sending until the body is non-empty", async () => {
    const user = userEvent.setup();
    renderThread();

    const submit = screen.getByRole("button", { name: "发表评论" });
    expect(submit).toBeDisabled();

    await user.type(screen.getByLabelText("评论正文"), "非空");
    expect(submit).toBeEnabled();
  });
});
