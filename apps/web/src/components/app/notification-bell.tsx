"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { Notification } from "@/lib/api/types";
import { useNotifications } from "@/lib/hooks/collaboration";
import { formatDateTime } from "@/lib/issues";

const kindLabels: Record<string, string> = {
  turn_assigned: "轮到你",
  review_ready: "待审核",
  run_failed: "运行失败",
  comment_created: "新评论",
};

export function NotificationBell({ slug }: { slug: string }) {
  const notifications = useNotifications(slug);
  const queryClient = useQueryClient();
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);

  const unread = notifications.data?.unread ?? 0;
  const items = notifications.data?.notifications ?? [];

  async function refresh() {
    await queryClient.invalidateQueries({ queryKey: ["notifications", slug] });
    await queryClient.invalidateQueries({ queryKey: ["inbox", slug] });
  }

  async function openNotification(notification: Notification) {
    setBusy(true);
    try {
      if (!notification.read_at) {
        await apiFetch(`/api/me/notifications/${notification.id}/read`, {
          method: "POST",
        });
      }
    } catch (err) {
      if (!(err instanceof ApiError)) {
        setBusy(false);
        return;
      }
    }
    await refresh();
    setBusy(false);
    if (notification.issue_id) {
      window.location.assign(`/w/${slug}/issues/${notification.issue_id}`);
    }
  }

  async function markAllRead() {
    setBusy(true);
    try {
      await apiFetch(
        `/api/me/notifications/read-all?workspace_id=${encodeURIComponent(slug)}`,
        { method: "POST" },
      );
      await refresh();
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="relative">
      <button
        type="button"
        onClick={() => setOpen((value) => !value)}
        aria-expanded={open}
        aria-label={unread > 0 ? `通知，${unread} 条未读` : "通知"}
        className="relative rounded-md border border-line bg-paper-raised p-2 text-ink-muted hover:border-potato hover:text-ink"
      >
        <svg
          aria-hidden="true"
          viewBox="0 0 24 24"
          className="h-5 w-5"
          fill="none"
          stroke="currentColor"
          strokeWidth="1.8"
        >
          <path d="M6 9a6 6 0 1 1 12 0c0 4 1.5 5.5 1.5 5.5h-15S6 13 6 9Z" />
          <path d="M10 18a2 2 0 0 0 4 0" />
        </svg>
        {unread > 0 ? (
          <span className="absolute -right-1.5 -top-1.5 min-w-5 rounded-full bg-ember px-1 text-center font-mono text-[10px] leading-5 text-paper-raised">
            {unread > 99 ? "99+" : unread}
          </span>
        ) : null}
      </button>

      {open ? (
        <div className="absolute right-0 z-30 mt-2 w-[min(92vw,22rem)] overflow-hidden rounded-lg border border-line bg-paper-raised shadow-[0_24px_60px_-40px_rgba(36,23,15,0.6)]">
          <div className="flex items-center justify-between border-b border-line px-4 py-3">
            <p className="font-display text-base font-semibold">通知</p>
            <button
              type="button"
              onClick={markAllRead}
              disabled={busy || unread === 0}
              className="text-xs font-medium text-ink-muted underline decoration-line underline-offset-4 hover:text-ink disabled:opacity-50"
            >
              全部已读
            </button>
          </div>
          {notifications.isPending ? (
            <p className="px-4 py-6 text-sm text-ink-muted">正在加载…</p>
          ) : items.length === 0 ? (
            <p className="px-4 py-6 text-sm text-ink-muted">暂时没有通知。</p>
          ) : (
            <ul className="max-h-96 divide-y divide-line overflow-y-auto">
              {items.map((notification) => (
                <li key={notification.id}>
                  <button
                    type="button"
                    onClick={() => openNotification(notification)}
                    disabled={busy}
                    className="flex w-full items-start gap-3 px-4 py-3 text-left hover:bg-paper disabled:opacity-60"
                  >
                    <span
                      aria-hidden="true"
                      className={`mt-1.5 h-1.5 w-1.5 shrink-0 rounded-full ${
                        notification.read_at ? "bg-line" : "bg-ember"
                      }`}
                    />
                    <span className="min-w-0">
                      <span className="block text-sm font-medium">
                        {kindLabels[notification.kind] ?? notification.kind}
                        {notification.issue_title
                          ? ` · ${notification.issue_title}`
                          : ""}
                      </span>
                      <span className="mt-0.5 block truncate text-xs text-ink-muted">
                        {notification.actor_label || "系统"} ·{" "}
                        {formatDateTime(notification.created_at)}
                      </span>
                    </span>
                  </button>
                </li>
              ))}
            </ul>
          )}
        </div>
      ) : null}
    </div>
  );
}
