"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useIssueList } from "@/lib/hooks/workspace-data";
import { formatDateTime, issueStatusLabel } from "@/lib/issues";
import { HolderAvatar } from "@/components/ui/holder-avatar";
import { TurnStateBadge, waitingLabel } from "@/components/ui/turn-state-badge";

export default function IssuesPage() {
  const params = useParams<{ workspace: string }>();
  const slug = params.workspace;
  const issues = useIssueList(slug);
  const items = issues.data?.pages.flatMap((page) => page.issues) ?? [];

  return (
    <div>
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <p className="font-mono text-[11px] uppercase tracking-[0.16em] text-potato">
            工作区
          </p>
          <h1 className="mt-2 font-display text-3xl font-semibold tracking-tight">
            所有在路上的土豆。
          </h1>
          <p className="mt-2 max-w-2xl leading-relaxed text-ink-muted">
            每条路线和当前承接人都列在这里。打开一项，可以交棒、审核智能体，或查看它为什么停住。
          </p>
        </div>
        <Link
          href={`/w/${slug}/issues/new`}
          className="rounded-md bg-ember px-4 py-2.5 font-medium text-paper-raised hover:bg-ember-strong"
        >
          发起接力
        </Link>
      </div>

      <section className="mt-7">
        {issues.isPending ? (
          <div className="space-y-3" aria-busy="true">
            {[0, 1, 2].map((index) => (
              <div
                key={index}
                className="h-28 animate-pulse rounded-lg bg-line/40"
              />
            ))}
          </div>
        ) : issues.isError ? (
          <div className="rounded-lg border border-line bg-paper-raised p-6">
            <p className="text-ink-muted">任务加载失败。</p>
            <button
              type="button"
              onClick={() => issues.refetch()}
              className="mt-3 rounded-md border border-line bg-paper px-3 py-2 text-sm font-medium hover:border-potato"
            >
              重试
            </button>
          </div>
        ) : items.length === 0 ? (
          <div className="rounded-lg border border-dashed border-line p-8 text-center">
            <h2 className="font-display text-xl font-semibold">
              还没有土豆上路。
            </h2>
            <p className="mx-auto mt-2 max-w-md text-sm leading-relaxed text-ink-muted">
              试着排一条“智能体 → 你审核 → 智能体”的路线。第一棒会立刻开始。
            </p>
            <Link
              href={`/w/${slug}/issues/new`}
              className="mt-5 inline-flex rounded-md bg-ember px-4 py-2.5 font-medium text-paper-raised hover:bg-ember-strong"
            >
              发起接力
            </Link>
          </div>
        ) : (
          <ul className="space-y-3">
            {items.map((issue) => (
              <li key={issue.id}>
                <Link
                  href={`/w/${slug}/issues/${issue.id}`}
                  className="block rounded-lg border border-line bg-paper-raised p-5 hover:border-potato"
                >
                  <div className="flex flex-wrap items-start justify-between gap-3">
                    <div className="min-w-0">
                      <div className="flex flex-wrap items-center gap-2">
                        <h2 className="truncate font-display text-xl font-semibold">
                          {issue.title}
                        </h2>
                        <span className="font-mono text-[10px] uppercase tracking-[0.12em] text-ink-muted">
                          {issueStatusLabel(issue.status)}
                        </span>
                      </div>
                      <p className="mt-1 text-xs text-ink-muted">
                        已完成 {issue.done_count} / {issue.turn_count} 棒 ·
                        更新于 {formatDateTime(issue.updated_at)}
                      </p>
                    </div>

                    {issue.current_turn ? (
                      <div className="flex items-center gap-2.5">
                        <HolderAvatar
                          kind={issue.current_turn.holder_kind}
                          label={issue.current_turn.holder_label}
                          color={issue.current_turn.holder_color}
                          size="sm"
                        />
                        <div className="text-right">
                          <TurnStateBadge state={issue.current_turn.state} />
                          <p className="mt-1 max-w-[16rem] truncate text-xs text-ink-muted">
                            {issue.current_turn.state === "waiting"
                              ? waitingLabel(issue.current_turn.waiting_reason)
                              : `${issue.current_turn.holder_label} · ${issue.current_turn.title}`}
                          </p>
                        </div>
                      </div>
                    ) : (
                      <span className="font-mono text-[10px] uppercase tracking-wider text-ink-muted">
                        暂无进行中的回合
                      </span>
                    )}
                  </div>
                </Link>
              </li>
            ))}
          </ul>
        )}

        {issues.hasNextPage ? (
          <div className="mt-5 flex justify-center">
            <button
              type="button"
              onClick={() => issues.fetchNextPage()}
              disabled={issues.isFetchingNextPage}
              className="rounded-md border border-line bg-paper-raised px-4 py-2.5 font-medium hover:border-potato disabled:opacity-60"
            >
              {issues.isFetchingNextPage ? "加载中…" : "加载更多"}
            </button>
          </div>
        ) : null}
      </section>
    </div>
  );
}
