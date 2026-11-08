"use client";

import Link from "next/link";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import { useMe } from "@/lib/auth/use-me";
import { useInbox, useNotifications } from "@/lib/hooks/collaboration";
import { useDashboardIssues, useIssue } from "@/lib/hooks/workspace-data";
import { formatDateTime } from "@/lib/issues";
import {
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
} from "@/components/ui/form";
import { Pill } from "@/components/ui/platform";

type MobileTab = "inbox" | "tasks" | "notifications" | "settings";

export default function MobilePage() {
  const me = useMe();
  const workspace = me.data?.memberships[0];
  const slug = workspace?.workspace_slug ?? "";
  const inbox = useInbox(slug, Boolean(slug));
  const issues = useDashboardIssues(slug, Boolean(slug));
  const notifications = useNotifications(slug, Boolean(slug));
  const [tab, setTab] = useState<MobileTab>("inbox");
  const [selectedIssue, setSelectedIssue] = useState<string | null>(null);
  const issue = useIssue(slug, selectedIssue ?? "");

  if (me.isPending) {
    return (
      <PhoneFrame>
        <p className="p-6 text-sm text-ink-muted">正在读取账号…</p>
      </PhoneFrame>
    );
  }
  if (!me.data) {
    return (
      <PhoneFrame>
        <div className="flex h-full flex-col justify-center p-6">
          <h1 className="font-display text-3xl font-medium tracking-[-0.04em]">
            需要先登录。
          </h1>
          <p className="mt-2 text-[13px] text-ink-muted">
            移动端复用工作区账号；登录后看轮到你处理的回合。
          </p>
          <Link href="/mobile/login" className={`${buttonPrimaryClass} mt-5`}>
            去登录
          </Link>
        </div>
      </PhoneFrame>
    );
  }
  if (!workspace) {
    return (
      <PhoneFrame>
        <div className="p-6">
          <h1 className="font-display text-2xl font-medium">还没有工作区。</h1>
          <Link href="/w/new" className={`${buttonPrimaryClass} mt-4`}>
            创建工作区
          </Link>
        </div>
      </PhoneFrame>
    );
  }

  if (selectedIssue) {
    return (
      <PhoneFrame title={issue.data?.issue.title ?? "任务"}>
        <MobileIssue
          slug={slug}
          issueId={selectedIssue}
          detail={issue.data}
          loading={issue.isPending}
          onBack={() => setSelectedIssue(null)}
          onRefresh={() => void issue.refetch()}
        />
      </PhoneFrame>
    );
  }

  return (
    <PhoneFrame title={workspace.workspace_name}>
      <div className="flex h-full min-h-[600px] flex-col">
        <main className="min-h-0 flex-1 overflow-y-auto px-4 pb-20 pt-3">
          {tab === "inbox" ? (
            <MobileInbox
              items={inbox.data?.items ?? []}
              loading={inbox.isPending}
              onOpen={setSelectedIssue}
            />
          ) : tab === "tasks" ? (
            <MobileTasks
              items={issues.data?.issues ?? []}
              loading={issues.isPending}
              onOpen={setSelectedIssue}
            />
          ) : tab === "notifications" ? (
            <MobileNotifications
              items={notifications.data?.notifications ?? []}
              loading={notifications.isPending}
            />
          ) : (
            <MobileSettings
              name={me.data.user.display_name}
              email={me.data.user.email}
              slug={slug}
            />
          )}
        </main>
        <nav className="absolute inset-x-0 bottom-0 flex border-t border-line bg-paper-raised/95 px-2 pb-2 pt-1 backdrop-blur">
          {[
            ["inbox", "收件箱"],
            ["tasks", "任务"],
            ["notifications", "通知"],
            ["settings", "设置"],
          ].map(([value, label]) => (
            <button
              key={value}
              type="button"
              onClick={() => setTab(value as MobileTab)}
              className={`flex flex-1 flex-col items-center gap-0.5 rounded-[8px] py-1.5 text-[10px] font-semibold ${
                tab === value ? "text-ember-strong" : "text-ink-muted"
              }`}
            >
              <span
                className={`h-1.5 w-1.5 rounded-full ${
                  tab === value ? "bg-ember" : "bg-transparent"
                }`}
              />
              {label}
            </button>
          ))}
        </nav>
      </div>
    </PhoneFrame>
  );
}

function PhoneFrame({
  children,
  title = "Hot Potato",
}: {
  children: React.ReactNode;
  title?: string;
}) {
  return (
    <div className="flex min-h-dvh items-center justify-center bg-slate px-3 py-5">
      <div className="relative w-full max-w-[390px] overflow-hidden rounded-[34px] border-[6px] border-[#0d1c22] bg-paper shadow-[0_30px_80px_rgba(0,0,0,0.45)]">
        <div className="flex items-center justify-between bg-paper px-5 pb-1 pt-2 text-[10px] font-semibold text-ink-muted">
          <span>9:41</span>
          <span className="max-w-[180px] truncate">{title}</span>
          <span>◒ ▮▮▮</span>
        </div>
        {children}
      </div>
    </div>
  );
}

function MobileInbox({
  items,
  loading,
  onOpen,
}: {
  items: import("@/lib/api/types").InboxItem[];
  loading: boolean;
  onOpen: (issueId: string) => void;
}) {
  return (
    <div>
      <h1 className="font-display text-[30px] font-medium tracking-[-0.04em]">
        轮到你。
      </h1>
      <p className="mt-1 text-[12px] text-ink-muted">
        审核、失败和离线都收在这里。
      </p>
      {loading ? (
        <p className="mt-5 text-sm text-ink-muted">加载中…</p>
      ) : items.length === 0 ? (
        <p className="mt-5 text-sm text-ink-muted">没有等你处理的回合。</p>
      ) : (
        <ul className="mt-4 space-y-2">
          {items.map((item) => (
            <li key={`${item.kind}-${item.issue_id}-${item.turn_id}`}>
              <button
                type="button"
                onClick={() => onOpen(item.issue_id)}
                className="w-full rounded-[12px] bg-paper-raised p-3 text-left"
              >
                <span className="flex items-start justify-between gap-2">
                  <strong className="text-[13px] leading-snug">
                    {item.issue_title}
                  </strong>
                  <Pill
                    tone={
                      item.kind === "review"
                        ? "warn"
                        : item.kind === "failed"
                          ? "danger"
                          : "info"
                    }
                  >
                    {item.kind === "review"
                      ? "审核"
                      : item.kind === "failed"
                        ? "失败"
                        : item.kind === "offline"
                          ? "离线"
                          : "我的"}
                  </Pill>
                </span>
                <span className="mt-1 block text-[11px] text-ink-muted">
                  第 {item.position} 棒 · {item.turn_title}
                </span>
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function MobileTasks({
  items,
  loading,
  onOpen,
}: {
  items: import("@/lib/api/types").IssueSummary[];
  loading: boolean;
  onOpen: (issueId: string) => void;
}) {
  return (
    <div>
      <div className="flex items-center justify-between gap-3">
        <h1 className="font-display text-[30px] font-medium tracking-[-0.04em]">
          任务。
        </h1>
        <Link
          href="/w/new"
          className="text-[12px] font-semibold text-ember-strong"
        >
          新建
        </Link>
      </div>
      {loading ? (
        <p className="mt-5 text-sm text-ink-muted">加载中…</p>
      ) : (
        <ul className="mt-4 space-y-2">
          {items.map((item) => (
            <li key={item.id}>
              <button
                type="button"
                onClick={() => onOpen(item.id)}
                className="w-full rounded-[12px] bg-paper-raised p-3 text-left"
              >
                <span className="block text-[13px] font-semibold">
                  {item.title}
                </span>
                <span className="mt-1 block text-[11px] text-ink-muted">
                  {item.done_count}/{item.turn_count} 棒 · {item.status}
                </span>
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function MobileNotifications({
  items,
  loading,
}: {
  items: import("@/lib/api/types").Notification[];
  loading: boolean;
}) {
  return (
    <div>
      <h1 className="font-display text-[30px] font-medium tracking-[-0.04em]">
        通知。
      </h1>
      {loading ? (
        <p className="mt-5 text-sm text-ink-muted">加载中…</p>
      ) : items.length === 0 ? (
        <p className="mt-5 text-sm text-ink-muted">还没有通知。</p>
      ) : (
        <ul className="mt-4 space-y-2">
          {items.map((item) => (
            <li key={item.id} className="rounded-[12px] bg-paper-raised p-3">
              <p className="text-[12px] font-semibold">{item.issue_title}</p>
              <p className="mt-0.5 text-[11px] text-ink-muted">
                {item.actor_label} · {formatDateTime(item.created_at)}
              </p>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function MobileSettings({
  name,
  email,
  slug,
}: {
  name: string;
  email: string;
  slug: string;
}) {
  async function signOut() {
    try {
      await apiFetch("/api/auth/logout", { method: "POST" });
    } catch {
      // Best effort.
    }
    window.location.assign("/mobile/login");
  }
  return (
    <div>
      <h1 className="font-display text-[30px] font-medium tracking-[-0.04em]">
        设置。
      </h1>
      <dl className="mt-4 space-y-3 text-[13px]">
        <div className="flex justify-between gap-3 border-b border-line pb-2">
          <dt className="text-ink-muted">账号</dt>
          <dd className="font-semibold">{name}</dd>
        </div>
        <div className="flex justify-between gap-3 border-b border-line pb-2">
          <dt className="text-ink-muted">邮箱</dt>
          <dd className="truncate">{email}</dd>
        </div>
        <div className="flex justify-between gap-3 border-b border-line pb-2">
          <dt className="text-ink-muted">工作区</dt>
          <dd>/w/{slug}</dd>
        </div>
      </dl>
      <div className="mt-5 flex flex-col gap-2">
        <Link href={`/w/${slug}/settings`} className={buttonSecondaryClass}>
          工作区设置
        </Link>
        <Link href="/mobile/login" className={buttonSecondaryClass}>
          切换账号
        </Link>
        <button
          type="button"
          onClick={signOut}
          className={buttonSecondaryClass}
        >
          退出登录
        </button>
      </div>
      <p className="mt-4 text-[11px] leading-relaxed text-ink-muted">
        只读产物只在移动端预览；下载和完整日志请到 Web 或桌面端。
      </p>
    </div>
  );
}

function MobileIssue({
  slug,
  issueId,
  detail,
  loading,
  onBack,
  onRefresh,
}: {
  slug: string;
  issueId: string;
  detail?: import("@/lib/api/types").IssueDetail;
  loading: boolean;
  onBack: () => void;
  onRefresh: () => void;
}) {
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const current = detail?.turns.find(
    (turn) => turn.id === detail?.current_turn_id,
  );
  const isReview = current?.state === "review";

  async function decide(action: "approve" | "reject") {
    if (!current) return;
    setBusy(true);
    setError(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/issues/${encodeURIComponent(issueId)}/turns/${encodeURIComponent(current.id)}/${action === "approve" ? "approve" : "skip"}`,
        action === "approve"
          ? { method: "POST" }
          : { method: "POST", body: { reason: "review_rejected" } },
      );
      onRefresh();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "操作失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="min-h-[600px] px-4 pb-6 pt-2">
      <button
        type="button"
        onClick={onBack}
        className="text-[12px] font-semibold text-ink-muted"
      >
        ← 返回
      </button>
      {loading ? (
        <p className="mt-4 text-sm text-ink-muted">加载中…</p>
      ) : detail ? (
        <>
          <h1 className="mt-3 font-display text-[26px] font-medium leading-[1.12] tracking-[-0.04em]">
            {detail.issue.title}
          </h1>
          <p className="mt-1 text-[11px] text-ink-muted">
            {detail.turns.length} 棒 ·{" "}
            {detail.issue.status === "done" ? "已完成" : "进行中"}
          </p>
          <div className="mt-4 space-y-1.5">
            {detail.turns.map((turn) => (
              <div
                key={turn.id}
                className={`flex items-center gap-2 rounded-[10px] px-3 py-2 text-[12px] ${
                  turn.id === detail.current_turn_id
                    ? "bg-teal-soft font-semibold text-ember-strong"
                    : "bg-paper-raised text-ink-muted"
                }`}
              >
                <span className="inline-flex h-5 w-5 items-center justify-center rounded-full bg-paper-deep text-[10px]">
                  {turn.position}
                </span>
                <span className="min-w-0 flex-1 truncate">{turn.title}</span>
                <span className="text-[10px]">{turn.state}</span>
              </div>
            ))}
          </div>
          {detail.latest_handoff ? (
            <section className="mt-4 rounded-[12px] bg-paper-raised p-3">
              <p className="text-[11px] font-semibold">交接摘要</p>
              <p className="mt-1 whitespace-pre-wrap text-[12px] leading-relaxed text-ink-muted">
                {detail.latest_handoff.summary}
              </p>
            </section>
          ) : null}
          {error ? <FormError>{error}</FormError> : null}
          {isReview ? (
            <div className="mt-4 flex flex-col gap-2">
              <button
                type="button"
                onClick={() => decide("approve")}
                disabled={busy}
                className={`${buttonPrimaryClass} w-full`}
              >
                通过并继续
              </button>
              <button
                type="button"
                onClick={() => decide("reject")}
                disabled={busy}
                className={`${buttonSecondaryClass} w-full`}
              >
                打回重做
              </button>
            </div>
          ) : null}
          <Link
            href={`/w/${slug}/issues/${issueId}`}
            className="mt-4 block text-center text-[12px] font-semibold text-ember-strong"
          >
            在 Web 查看完整日志与 Diff ↗
          </Link>
        </>
      ) : (
        <p className="mt-4 text-sm text-ink-muted">任务加载失败。</p>
      )}
    </div>
  );
}
