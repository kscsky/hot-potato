"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useMemo, useState } from "react";
import { useIssueList } from "@/lib/hooks/workspace-data";
import { useMe } from "@/lib/auth/use-me";
import { formatDateTime } from "@/lib/issues";
import type { IssueSummary } from "@/lib/api/types";
import { HolderAvatar } from "@/components/ui/holder-avatar";
import { TurnStateBadge, waitingLabel } from "@/components/ui/turn-state-badge";
import { buttonPrimaryClass, inputClass } from "@/components/ui/form";

const filters = [
  { key: "all", label: "全部" },
  { key: "active", label: "进行中" },
  { key: "review", label: "待审核" },
  { key: "waiting", label: "已停住" },
  { key: "done", label: "已完成" },
] as const;

type FilterKey = (typeof filters)[number]["key"];

function category(issue: IssueSummary): Exclude<FilterKey, "all"> {
  if (issue.status === "done" || issue.status === "cancelled") return "done";
  if (issue.current_turn?.state === "review") return "review";
  if (issue.current_turn?.state === "waiting") return "waiting";
  return "active";
}

const statusStyles: Record<
  Exclude<FilterKey, "all">,
  { label: string; className: string }
> = {
  active: { label: "进行中", className: "bg-teal-soft text-ember-strong" },
  review: { label: "待审核", className: "bg-warning-soft text-[#865814]" },
  waiting: { label: "已停住", className: "bg-paper-deep text-ink-muted" },
  done: { label: "已完成", className: "bg-success-soft text-leaf" },
};

export default function IssuesPage() {
  const params = useParams<{ workspace: string }>();
  const slug = params.workspace;
  const me = useMe();
  const issues = useIssueList(slug);
  const membership = me.data?.memberships.find(
    (item) => item.workspace_slug === slug,
  );
  const isViewer = membership?.role === "viewer";
  const [filter, setFilter] = useState<FilterKey>("all");
  const [query, setQuery] = useState("");
  const items = useMemo(
    () => issues.data?.pages.flatMap((page) => page.issues) ?? [],
    [issues.data],
  );

  const visible = useMemo(() => {
    const normalized = query.trim().toLowerCase();
    return items.filter((issue) => {
      if (filter !== "all" && category(issue) !== filter) return false;
      if (!normalized) return true;
      return (
        issue.title.toLowerCase().includes(normalized) ||
        issue.id.toLowerCase().includes(normalized)
      );
    });
  }, [items, filter, query]);

  const counts = useMemo(() => {
    const result: Record<string, number> = { all: items.length };
    for (const issue of items) {
      const key = category(issue);
      result[key] = (result[key] ?? 0) + 1;
    }
    return result;
  }, [items]);

  return (
    <div className="hp-rise">
      <div className="flex flex-wrap items-end justify-between gap-7">
        <div>
          <h1 className="max-w-[900px] overflow-hidden font-display text-[clamp(36px,4vw,52px)] font-medium leading-[1.08] tracking-[-0.045em]">
            <span className="hp-title-reveal">所有在路上的任务。</span>
          </h1>
          <p className="mt-3.5 max-w-[650px] text-base leading-[1.65] text-ink-muted">
            每条路线和当前承接人都列在这里。打开一项，可以交棒、审核智能体，或查看它为什么停住。
          </p>
        </div>
        {!isViewer ? (
          <Link href={`/w/${slug}/issues/new`} className={buttonPrimaryClass}>
            发起接力
          </Link>
        ) : null}
      </div>

      <div className="mt-6 flex flex-wrap items-center gap-2.5">
        <div className="flex flex-wrap gap-1.5" aria-label="筛选任务">
          {filters.map((item) => (
            <button
              key={item.key}
              type="button"
              aria-pressed={filter === item.key}
              onClick={() => setFilter(item.key)}
              className={`rounded-full px-3.5 py-2 text-[13px] font-semibold transition-colors ${
                filter === item.key
                  ? "bg-slate text-white"
                  : "bg-paper-raised text-ink-muted hover:bg-teal-soft hover:text-ink"
              }`}
            >
              {item.label}
              <span
                className={`ml-1.5 ${filter === item.key ? "text-white/60" : "text-ink-muted/70"}`}
              >
                {counts[item.key] ?? 0}
              </span>
            </button>
          ))}
        </div>
        <div className="ml-auto min-w-[220px] flex-1 sm:max-w-[320px]">
          <input
            type="search"
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            placeholder="搜索标题或 ID"
            aria-label="搜索任务"
            className={`${inputClass} !mt-0 h-[42px]`}
          />
        </div>
      </div>

      <section className="mt-4">
        {issues.isPending ? (
          <div className="space-y-3" aria-busy="true">
            {[0, 1, 2].map((index) => (
              <div
                key={index}
                className="h-28 animate-pulse rounded-[18px] bg-paper-raised"
              />
            ))}
          </div>
        ) : issues.isError ? (
          <div className="rounded-[20px] bg-paper-raised p-6">
            <p className="text-ink-muted">任务加载失败。</p>
            <button
              type="button"
              onClick={() => issues.refetch()}
              className="mt-3 rounded-[10px] bg-paper-deep px-3.5 py-2 text-sm font-semibold hover:bg-line"
            >
              重试
            </button>
          </div>
        ) : items.length === 0 ? (
          <div className="flex flex-col items-center rounded-[24px] bg-paper-raised px-6 py-16 text-center">
            <span className="inline-flex h-16 w-16 items-center justify-center rounded-[20px] bg-teal-soft text-ember-strong">
              <svg
                aria-hidden="true"
                viewBox="0 0 24 24"
                className="h-6 w-6"
                fill="none"
                stroke="currentColor"
                strokeWidth="1.8"
                strokeLinecap="round"
                strokeLinejoin="round"
              >
                <path d="M5 12h14M13 6l6 6-6 6" />
              </svg>
            </span>
            <h2 className="mt-5 font-display text-2xl font-medium tracking-[-0.03em]">
              还没有进行中的任务。
            </h2>
            <p className="mt-2 max-w-[470px] text-base leading-[1.65] text-ink-muted">
              试着排一条“智能体 → 你审核 → 智能体”的路线。第一棒会立刻开始。
            </p>
            {!isViewer ? (
              <Link
                href={`/w/${slug}/issues/new`}
                className={`${buttonPrimaryClass} mt-6`}
              >
                发起接力
              </Link>
            ) : null}
          </div>
        ) : visible.length === 0 ? (
          <div className="rounded-[20px] bg-paper-raised p-8 text-center text-[13px] text-ink-muted">
            没有匹配的任务。换个筛选或搜索词试试。
          </div>
        ) : (
          <ul className="space-y-2">
            {visible.map((issue) => {
              const kind = category(issue);
              const status = statusStyles[kind];
              return (
                <li key={issue.id}>
                  <Link
                    href={`/w/${slug}/issues/${issue.id}`}
                    className="group grid gap-3 rounded-[18px] bg-paper-raised px-5 py-4 transition-colors hover:bg-white sm:grid-cols-[minmax(0,1fr)_170px_170px]"
                  >
                    <div className="min-w-0">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="font-mono text-[11px] font-medium text-ink-muted">
                          {issue.id.slice(0, 8)}
                        </span>
                        <span
                          className={`rounded-full px-2 py-0.5 text-[11px] font-semibold ${status.className}`}
                        >
                          {status.label}
                        </span>
                      </div>
                      <h2 className="mt-1.5 truncate text-[16px] font-semibold tracking-[-0.01em]">
                        {issue.title}
                      </h2>
                      <p className="mt-1 text-[12px] text-ink-muted">
                        已完成 {issue.done_count} / {issue.turn_count} 棒 ·
                        更新于 {formatDateTime(issue.updated_at)}
                      </p>
                    </div>

                    <div className="flex items-center gap-2.5 sm:justify-start">
                      {issue.current_turn ? (
                        <>
                          <HolderAvatar
                            kind={issue.current_turn.holder_kind}
                            label={issue.current_turn.holder_label}
                            color={issue.current_turn.holder_color}
                            size="sm"
                          />
                          <div className="min-w-0">
                            <p className="truncate text-[13px] font-semibold">
                              {issue.current_turn.holder_label}
                            </p>
                            <p className="truncate text-[11px] text-ink-muted">
                              {issue.current_turn.title}
                            </p>
                          </div>
                        </>
                      ) : (
                        <span className="text-[12px] text-ink-muted">
                          暂无进行中的回合
                        </span>
                      )}
                    </div>

                    <div className="flex items-start justify-between gap-2 sm:flex-col sm:items-end sm:text-right">
                      {issue.current_turn ? (
                        <>
                          <TurnStateBadge
                            state={issue.current_turn.state}
                            isCurrentHolder={
                              issue.current_turn.holder_kind === "member" &&
                              issue.current_turn.holder_id === me.data?.user.id
                            }
                          />
                          <p className="max-w-[220px] truncate text-[11px] text-ink-muted">
                            {issue.current_turn.state === "waiting"
                              ? waitingLabel(issue.current_turn.waiting_reason)
                              : issue.current_turn.title}
                          </p>
                        </>
                      ) : null}
                    </div>
                  </Link>
                </li>
              );
            })}
          </ul>
        )}

        {issues.hasNextPage ? (
          <div className="mt-5 flex justify-center">
            <button
              type="button"
              onClick={() => issues.fetchNextPage()}
              disabled={issues.isFetchingNextPage}
              className="rounded-[10px] bg-paper-raised px-4 py-2.5 text-sm font-semibold hover:bg-teal-soft disabled:opacity-60"
            >
              {issues.isFetchingNextPage ? "加载中…" : "加载更多"}
            </button>
          </div>
        ) : null}
      </section>
    </div>
  );
}
