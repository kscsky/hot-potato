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

export function NotificationBell({
  slug,
  tone = "light",
}: {
  slug: string;
  tone?: "light" | "dark";
}) {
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
    setOpen(false);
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
        className={
          tone === "dark"
            ? "relative inline-flex h-9 w-9 items-center justify-center rounded-[10px] text-slate-muted transition-colors hover:bg-slate-raised hover:text-white"
            : "relative inline-flex h-10 w-10 items-center justify-center rounded-[10px] text-ink-muted transition-colors hover:bg-paper-deep hover:text-ink"
        }
      >
        <svg
          aria-hidden="true"
          viewBox="0 0 24 24"
          className="h-[18px] w-[18px]"
          fill="none"
          stroke="currentColor"
          strokeWidth="1.7"
          strokeLinecap="round"
          strokeLinejoin="round"
        >
          <path d="M18 8a6 6 0 0 0-12 0c0 7-3 8-3 8h18s-3-1-3-8" />
          <path d="M13.7 21a2 2 0 0 1-3.4 0" />
        </svg>
        {unread > 0 ? (
          <span
            className={`absolute right-1.5 top-1.5 h-[7px] w-[7px] rounded-full bg-[#d76a5f] ring-2 ${
              tone === "dark" ? "ring-slate" : "ring-paper-raised"
            }`}
          />
        ) : null}
      </button>

      {open ? (
        <div
          className={
            tone === "dark"
              ? "absolute left-0 top-full z-50 mt-2 w-[min(92vw,20rem)] overflow-hidden rounded-[16px] bg-paper-raised text-ink shadow-[0_24px_64px_rgba(15,33,40,0.24)]"
              : "absolute right-0 z-50 mt-2 w-[min(92vw,20rem)] overflow-hidden rounded-[16px] bg-paper-raised text-ink shadow-[0_24px_64px_rgba(15,33,40,0.24)]"
          }
        >
          <div className="flex items-center justify-between px-4 py-3">
            <p className="text-sm font-semibold">通知</p>
            <button
              type="button"
              onClick={markAllRead}
              disabled={busy || unread === 0}
              className="text-[13px] font-medium text-ember-strong hover:underline disabled:opacity-50"
            >
              全部标为已读
            </button>
          </div>
          {notifications.isPending ? (
            <p className="px-4 py-6 text-sm text-ink-muted">正在加载…</p>
          ) : items.length === 0 ? (
            <p className="px-4 py-6 text-sm text-ink-muted">暂时没有通知。</p>
          ) : (
            <ul className="max-h-96 overflow-y-auto pb-2">
              {items.map((notification) => (
                <li key={notification.id}>
                  <button
                    type="button"
                    onClick={() => openNotification(notification)}
                    disabled={busy}
                    className="flex w-full items-start gap-3 rounded-[10px] px-3 py-3 text-left transition-colors hover:bg-paper-deep disabled:opacity-60"
                  >
                    <span
                      aria-hidden="true"
                      className={`mt-1.5 h-[7px] w-[7px] shrink-0 rounded-full ${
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
                      <span className="mt-0.5 block truncate text-[13px] text-ink-muted">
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
