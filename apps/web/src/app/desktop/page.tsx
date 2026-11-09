"use client";

import Link from "next/link";
import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import { useMe } from "@/lib/auth/use-me";
import { usePublicConfig } from "@/lib/api/use-public-config";
import { useInbox } from "@/lib/hooks/collaboration";
import { useIssue, useRuntimes } from "@/lib/hooks/workspace-data";
import { formatDateTime } from "@/lib/issues";
import {
  buttonGhostClass,
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
} from "@/components/ui/form";
import { Pill } from "@/components/ui/platform";

type DesktopTab = "inbox" | "review" | "runtimes" | "settings";

export default function DesktopPage() {
  const me = useMe();
  const config = usePublicConfig();
  const workspace = me.data?.memberships[0];
  const slug = workspace?.workspace_slug ?? "";
  const inbox = useInbox(slug, Boolean(slug));
  const runtimes = useRuntimes(slug, Boolean(slug));
  const [tab, setTab] = useState<DesktopTab>("inbox");
  const [selectedIssue, setSelectedIssue] = useState<string | null>(null);
  const items = inbox.data?.items ?? [];
  const reviewItem = selectedIssue
    ? items.find((item) => item.issue_id === selectedIssue)
    : items.find((item) => item.kind === "review");
  const reviewIssue = useIssue(slug, reviewItem?.issue_id ?? "");

  if (me.isPending) {
    return (
      <DesktopFrame>
        <p className="p-8 text-sm text-ink-muted">正在读取账号…</p>
      </DesktopFrame>
    );
  }
  if (!me.data) {
    return (
      <DesktopFrame>
        <div className="flex flex-col items-start gap-4 p-10">
          <h1 className="font-display text-3xl font-medium">
            需要先登录桌面端。
          </h1>
          <p className="max-w-[460px] text-sm leading-relaxed text-ink-muted">
            登录后会复用工作区权限；桌面端不会保存明文密码。
          </p>
          <Link href="/desktop/login" className={buttonPrimaryClass}>
            去登录
          </Link>
        </div>
      </DesktopFrame>
    );
  }
  if (!workspace) {
    return (
      <DesktopFrame>
        <div className="p-10">
          <h1 className="font-display text-2xl font-medium">还没有工作区。</h1>
          <Link href="/account" className={`${buttonPrimaryClass} mt-4`}>
            前往账号设置
          </Link>
        </div>
      </DesktopFrame>
    );
  }

  return (
    <DesktopFrame
      title={`${workspace.workspace_name} · Hot Potato`}
      right={
        <span className="inline-flex items-center gap-1.5 text-[11px] font-semibold text-leaf">
          <span className="h-1.5 w-1.5 rounded-full bg-[#55ad88]" /> 已连接
        </span>
      }
    >
      <div className="grid min-h-[560px] grid-cols-[190px_minmax(0,1fr)]">
        <aside className="border-r border-line bg-paper p-3">
          <div className="rounded-[10px] bg-paper-raised px-3 py-2.5">
            <p className="text-[13px] font-semibold">
              {workspace.workspace_name}
            </p>
            <p className="mt-0.5 text-[11px] text-ink-muted">/w/{slug}</p>
          </div>
          <nav className="mt-3 space-y-1">
            {[
              ["inbox", "收件箱"],
              ["review", "审核"],
              ["runtimes", "运行时"],
              ["settings", "设置"],
            ].map(([value, label]) => (
              <button
                key={value}
                type="button"
                onClick={() => setTab(value as DesktopTab)}
                className={`flex w-full items-center justify-between rounded-[8px] px-3 py-2 text-left text-[12px] font-semibold ${
                  tab === value
                    ? "bg-teal-soft text-ember-strong"
                    : "text-ink-muted hover:bg-paper-deep"
                }`}
              >
                {label}
                {value === "inbox" && items.length > 0 ? (
                  <span className="rounded-full bg-ember px-1.5 text-[10px] text-white">
                    {items.length}
                  </span>
                ) : null}
              </button>
            ))}
          </nav>
          <div className="mt-4 border-t border-line pt-3">
            <Link
              href={`/w/${slug}`}
              className="block rounded-[8px] px-3 py-2 text-[12px] text-ink-muted hover:bg-paper-deep"
            >
              在 Web 打开完整工作区 ↗
            </Link>
          </div>
        </aside>

        <main className="p-5">
          {tab === "inbox" ? (
            <InboxView
              items={items}
              loading={inbox.isPending}
              onOpen={(issueID) => {
                setSelectedIssue(issueID);
                setTab("review");
              }}
            />
          ) : tab === "review" ? (
            <ReviewView
              slug={slug}
              item={reviewItem}
              detail={reviewIssue.data}
              loading={reviewIssue.isPending}
              onRefresh={async () => {
                await inbox.refetch();
                await reviewIssue.refetch();
              }}
              onOpenInbox={() => setTab("inbox")}
            />
          ) : tab === "runtimes" ? (
            <RuntimesView
              slug={slug}
              runtimes={runtimes.data?.runtimes ?? []}
              loading={runtimes.isPending}
            />
          ) : (
            <SettingsView
              name={me.data.user.display_name}
              email={me.data.user.email}
              release={config.data?.release ?? "dev"}
              slug={slug}
            />
          )}
        </main>
      </div>
    </DesktopFrame>
  );
}

function DesktopFrame({
  children,
  title = "Hot Potato · Desktop",
  right,
}: {
  children: React.ReactNode;
  title?: string;
  right?: React.ReactNode;
}) {
  return (
    <div className="flex min-h-dvh items-center justify-center bg-slate px-4 py-6">
      <div className="w-full max-w-[980px] overflow-hidden rounded-[14px] bg-paper-raised shadow-[0_30px_90px_rgba(0,0,0,0.4)]">
        <div className="flex items-center gap-2 border-b border-line bg-paper px-4 py-2.5">
          <span className="h-2.5 w-2.5 rounded-full bg-[#e47a71]" />
          <span className="h-2.5 w-2.5 rounded-full bg-butter" />
          <span className="h-2.5 w-2.5 rounded-full bg-[#55ad88]" />
          <span className="ml-3 min-w-0 flex-1 truncate text-[11px] font-semibold text-ink-muted">
            {title}
          </span>
          {right}
        </div>
        {children}
      </div>
    </div>
  );
}

function InboxView({
  items,
  loading,
  onOpen,
}: {
  items: NonNullable<ReturnType<typeof useInbox>["data"]>["items"];
  loading: boolean;
  onOpen: (issueId: string) => void;
}) {
  return (
    <div>
      <h1 className="font-display text-[28px] font-medium tracking-[-0.04em]">
        轮到你。
      </h1>
      <p className="mt-1 text-[12px] text-ink-muted">
        Inbox 只列需要你处理的回合；完整路线在 Web 或桌面审核页。
      </p>
      {loading ? (
        <p className="mt-5 text-sm text-ink-muted">正在加载…</p>
      ) : items.length === 0 ? (
        <p className="mt-5 text-sm text-ink-muted">现在没有等你处理的回合。</p>
      ) : (
        <ul className="mt-4 space-y-1.5">
          {items.map((item) => (
            <li key={`${item.kind}-${item.issue_id}-${item.turn_id}`}>
              <button
                type="button"
                onClick={() => onOpen(item.issue_id)}
                className="flex w-full flex-wrap items-center gap-3 rounded-[10px] border border-line bg-paper px-3 py-2.5 text-left hover:bg-paper-deep"
              >
                <span className="inline-flex h-8 w-8 items-center justify-center rounded-full bg-teal-soft text-[12px] font-semibold text-ember-strong">
                  {(item.holder_label || "?").slice(0, 1)}
                </span>
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-[13px] font-semibold">
                    {item.issue_title}
                  </span>
                  <span className="block text-[11px] text-ink-muted">
                    第 {item.position} 棒 · {item.turn_title}
                  </span>
                </span>
                <Pill
                  tone={
                    item.kind === "review"
                      ? "warn"
                      : item.kind === "failed"
                        ? "danger"
                        : item.kind === "offline"
                          ? "muted"
                          : "info"
                  }
                >
                  {item.kind === "review"
                    ? "待审核"
                    : item.kind === "failed"
                      ? "失败"
                      : item.kind === "offline"
                        ? "离线"
                        : "轮到我"}
                </Pill>
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function ReviewView({
  slug,
  item,
  detail,
  loading,
  onRefresh,
  onOpenInbox,
}: {
  slug: string;
  item?: {
    issue_id: string;
    issue_title: string;
    turn_id: string;
    turn_title: string;
  };
  detail?: import("@/lib/api/types").IssueDetail;
  loading: boolean;
  onRefresh: () => Promise<void>;
  onOpenInbox: () => void;
}) {
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const queryClient = useQueryClient();

  if (!item) {
    return (
      <div>
        <h1 className="font-display text-[28px] font-medium tracking-[-0.04em]">
          审核。
        </h1>
        <p className="mt-3 text-sm text-ink-muted">没有待审核的交接包。</p>
        <button
          type="button"
          onClick={onOpenInbox}
          className={`${buttonSecondaryClass} mt-4`}
        >
          回到收件箱
        </button>
      </div>
    );
  }

  async function decide(action: "approve" | "reject") {
    if (!item) return;
    setBusy(true);
    setError(null);
    try {
      if (action === "approve") {
        await apiFetch(
          `/api/workspaces/${encodeURIComponent(slug)}/issues/${encodeURIComponent(item.issue_id)}/turns/${encodeURIComponent(item.turn_id)}/approve`,
          { method: "POST" },
        );
      } else {
        await apiFetch(
          `/api/workspaces/${encodeURIComponent(slug)}/issues/${encodeURIComponent(item.issue_id)}/turns/${encodeURIComponent(item.turn_id)}/skip`,
          { method: "POST", body: { reason: "review_rejected" } },
        );
      }
      await onRefresh();
      await queryClient.invalidateQueries({ queryKey: ["issue", slug] });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "操作失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h1 className="font-display text-[28px] font-medium tracking-[-0.04em]">
          审核 {item.issue_title}。
        </h1>
        <Pill tone="warn">待审核</Pill>
      </div>
      <p className="mt-1 text-[12px] text-ink-muted">
        第 {item.turn_id.slice(0, 8)} · {item.turn_title}
      </p>
      {error ? <FormError>{error}</FormError> : null}
      {loading ? (
        <p className="mt-4 text-sm text-ink-muted">正在读取交接包…</p>
      ) : detail ? (
        <div className="mt-4 space-y-3">
          <section className="rounded-[10px] border border-line bg-paper p-3.5">
            <p className="text-[12px] font-semibold">交接摘要</p>
            <p className="mt-1 whitespace-pre-wrap text-[13px] leading-relaxed text-ink-muted">
              {detail.latest_handoff?.summary || "还没有交接摘要。"}
            </p>
          </section>
          {detail.latest_handoff?.next_brief ? (
            <section className="rounded-[10px] border border-line bg-paper p-3.5">
              <p className="text-[12px] font-semibold">下一棒说明</p>
              <p className="mt-1 whitespace-pre-wrap text-[13px] leading-relaxed text-ink-muted">
                {detail.latest_handoff.next_brief}
              </p>
            </section>
          ) : null}
          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              onClick={() => decide("approve")}
              disabled={busy}
              className={buttonPrimaryClass}
            >
              通过并继续
            </button>
            <button
              type="button"
              onClick={() => decide("reject")}
              disabled={busy}
              className={buttonSecondaryClass}
            >
              打回重做
            </button>
            <Link
              href={`/w/${slug}/issues/${item.issue_id}`}
              className={buttonGhostClass}
            >
              查看完整日志与 Diff ↗
            </Link>
          </div>
        </div>
      ) : (
        <p className="mt-4 text-sm text-ink-muted">这个回合的详情加载失败。</p>
      )}
    </div>
  );
}

function RuntimesView({
  slug,
  runtimes,
  loading,
}: {
  slug: string;
  runtimes: import("@/lib/api/types").Runtime[];
  loading: boolean;
}) {
  return (
    <div>
      <h1 className="font-display text-[28px] font-medium tracking-[-0.04em]">
        本机 daemon。
      </h1>
      <p className="mt-1 text-[12px] text-ink-muted">
        桌面端只展示服务端心跳；启停 daemon 在本地应用里完成。
      </p>
      {loading ? (
        <p className="mt-4 text-sm text-ink-muted">正在读取运行时…</p>
      ) : runtimes.length === 0 ? (
        <p className="mt-4 text-sm text-ink-muted">还没有接入运行时。</p>
      ) : (
        <ul className="mt-4 space-y-2">
          {runtimes.map((runtime) => (
            <li
              key={runtime.id}
              className="flex flex-wrap items-center gap-3 rounded-[10px] border border-line bg-paper px-3 py-2.5"
            >
              <span
                className={`h-2 w-2 rounded-full ${runtime.online ? "bg-[#55ad88]" : "bg-[#e47a71]"}`}
              />
              <span className="min-w-0 flex-1">
                <strong className="block text-[13px]">{runtime.name}</strong>
                <span className="text-[11px] text-ink-muted">
                  {runtime.version || "版本未知"} ·{" "}
                  {runtime.online ? "在线" : "离线"} ·{" "}
                  {runtime.sandbox_kind === "container" ? "sandbox" : "宿主"}
                </span>
              </span>
              <Link
                href={`/w/${slug}/runtimes`}
                className="text-[11px] font-semibold text-ember-strong"
              >
                诊断 ↗
              </Link>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function SettingsView({
  name,
  email,
  release,
  slug,
}: {
  name: string;
  email: string;
  release: string;
  slug: string;
}) {
  async function signOut() {
    try {
      await apiFetch("/api/auth/logout", { method: "POST" });
    } catch {
      // Cookie cleanup is best effort.
    }
    window.location.assign("/desktop/login");
  }
  return (
    <div>
      <h1 className="font-display text-[28px] font-medium tracking-[-0.04em]">
        设置。
      </h1>
      <dl className="mt-4 space-y-3 text-[13px]">
        <div className="flex items-center justify-between gap-3 border-b border-line pb-2.5">
          <dt className="text-ink-muted">账号</dt>
          <dd className="font-semibold">{name}</dd>
        </div>
        <div className="flex items-center justify-between gap-3 border-b border-line pb-2.5">
          <dt className="text-ink-muted">邮箱</dt>
          <dd>{email}</dd>
        </div>
        <div className="flex items-center justify-between gap-3 border-b border-line pb-2.5">
          <dt className="text-ink-muted">工作区</dt>
          <dd>/w/{slug}</dd>
        </div>
        <div className="flex items-center justify-between gap-3 border-b border-line pb-2.5">
          <dt className="text-ink-muted">版本</dt>
          <dd>v{release} · 已是最新</dd>
        </div>
        <div className="flex items-center justify-between gap-3">
          <dt className="text-ink-muted">更新时间</dt>
          <dd>{formatDateTime(new Date().toISOString())}</dd>
        </div>
      </dl>
      <div className="mt-5 flex flex-wrap gap-2">
        <Link href="/account" className={buttonSecondaryClass}>
          账号设置
        </Link>
        <Link href={`/w/${slug}`} className={buttonGhostClass}>
          回到 Web
        </Link>
        <button type="button" onClick={signOut} className={buttonGhostClass}>
          退出登录
        </button>
      </div>
    </div>
  );
}
