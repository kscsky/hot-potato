import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { Notification } from "@/lib/api/types";
import { NotificationBell } from "./notification-bell";

const { useNotificationsMock, apiFetchMock } = vi.hoisted(() => ({
  useNotificationsMock: vi.fn(),
  apiFetchMock: vi.fn(),
}));

vi.mock("@/lib/hooks/collaboration", () => ({
  useNotifications: useNotificationsMock,
}));

vi.mock("@/lib/api/client", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/lib/api/client")>();
  return { ...actual, apiFetch: apiFetchMock };
});

function notification(overrides: Partial<Notification>): Notification {
  return {
    id: "n1",
    workspace_id: "w1",
    kind: "comment_created",
    issue_id: "",
    comment_id: "",
    actor_kind: "user",
    actor_id: "u2",
    actor_label: "Ada",
    issue_title: "发布最终稿",
    workspace_slug: "spud-lab",
    read_at: null,
    created_at: "2026-11-04T08:00:00Z",
    ...overrides,
  };
}

function renderBell(unread = 2, items: Notification[] = [notification({})]) {
  useNotificationsMock.mockReturnValue({
    data: { notifications: items, unread },
    isPending: false,
  });
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const invalidate = vi.spyOn(client, "invalidateQueries");
  const view = render(
    <QueryClientProvider client={client}>
      <NotificationBell slug="spud-lab" />
    </QueryClientProvider>,
  );
  return { ...view, invalidate };
}

beforeEach(() => {
  useNotificationsMock.mockReset();
  apiFetchMock.mockReset();
});

describe("NotificationBell", () => {
  it("shows the unread count on the bell", () => {
    renderBell(3);

    expect(
      screen.getByRole("button", { name: "通知，3 条未读" }),
    ).toBeInTheDocument();
    expect(screen.getByText("3")).toBeInTheDocument();
  });

  it("lists recent notifications and marks all as read", async () => {
    const user = userEvent.setup();
    apiFetchMock.mockResolvedValue({ updated: 2 });
    const { invalidate } = renderBell(2);

    await user.click(screen.getByRole("button", { name: "通知，2 条未读" }));

    expect(screen.getByText("通知")).toBeInTheDocument();
    expect(screen.getByText(/新评论 · 发布最终稿/)).toBeInTheDocument();
    expect(screen.getByText(/Ada/)).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "全部已读" }));

    await waitFor(() => {
      expect(apiFetchMock).toHaveBeenCalledWith(
        "/api/me/notifications/read-all?workspace_id=spud-lab",
        { method: "POST" },
      );
    });
    expect(invalidate).toHaveBeenCalledWith({
      queryKey: ["notifications", "spud-lab"],
    });
    expect(invalidate).toHaveBeenCalledWith({
      queryKey: ["inbox", "spud-lab"],
    });
  });

  it("marks a single notification as read", async () => {
    const user = userEvent.setup();
    apiFetchMock.mockResolvedValue({ updated: 1 });
    renderBell(1);

    await user.click(screen.getByRole("button", { name: "通知，1 条未读" }));
    await user.click(screen.getByRole("button", { name: /新评论/ }));

    await waitFor(() => {
      expect(apiFetchMock).toHaveBeenCalledWith(
        "/api/me/notifications/n1/read",
        { method: "POST" },
      );
    });
  });

  it("renders an empty state without notifications", async () => {
    const user = userEvent.setup();
    renderBell(0, []);

    expect(screen.getByRole("button", { name: "通知" })).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "通知" }));
    expect(screen.getByText("暂时没有通知。")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "全部已读" })).toBeDisabled();
  });
});
