"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import type { IssueSummary } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { useDashboardIssues } from "@/lib/hooks/workspace-data";
import { formatDateTime, roleLabel } from "@/lib/issues";
import { HolderAvatar } from "@/components/ui/holder-avatar";
import { TurnStateBadge, waitingLabel } from "@/components/ui/turn-state-badge";

export default function WorkspaceOverviewPage() {
  const params = useParams<{ workspace: string }>();
  const slug = params.workspace;
  const me = useMe();
  const issues = useDashboardIssues(slug);
  const membership = me.data?.memberships.find(
    (item) => item.workspace_slug === slug,
  );

  const items = issues.data?.issues ?? [];
  const userId = me.data?.user.id ?? "";

  const yourTurn = items.filter(
    (issue) =>
      issue.current_turn?.state === "ready" &&
      issue.current_turn.holder_kind === "member" &&
      issue.current_turn.holder_id === userId,
  );
  const moving = items.filter(
    (issue) =>
      issue.current_turn?.state === "running" ||
      issue.current_turn?.state === "review",
  );
  const cooling = items.filter(
    (issue) => issue.current_turn?.state === "waiting",
  );
  const recentlyDone = items
    .filter((issue) => issue.status === "done")
    .slice(0, 3);

  const allQuiet =
    yourTurn.length === 0 && moving.length === 0 && cooling.length === 0;

  return (
    <div>
      <p className="font-mono text-[11px] uppercase tracking-[0.16em] text-potato">
        {roleLabel(membership?.role)} · {membership?.workspace_name ?? "工作区"}
      </p>
      <h1 className="mt-2 font-display text-3xl font-semibold tracking-tight">
        {allQuiet ? "现在没有烫手的活。" : "现在需要你拍板。"}
      </h1>
      <p className="mt-2 max-w-2xl leading-relaxed text-ink-muted">
        {allQuiet
          ? "没有等待决策的回合。可以发起一条路线，或查看全部任务。"
          : "只看三类：轮到你的回合、智能体正在推进的回合，以及带着原因停住的路线。"}
      </p>

      <div className="mt-4 flex flex-wrap gap-2">
        <Link
          href={`/w/${slug}/issues/new`}
          className="rounded-md bg-ember px-4 py-2.5 font-medium text-paper-raised hover:bg-ember-strong"
        >
          发起接力
        </Link>
        <Link
          href={`/w/${slug}/issues`}
          className="rounded-md border border-line bg-paper-raised px-4 py-2.5 font-medium hover:border-potato"
        >
          全部任务
        </Link>
      </div>

      {issues.isError ? (
        <div className="mt-8 rounded-lg border border-line bg-paper-raised p-6">
          <p className="text-ink-muted">总览加载失败。</p>
          <button
            type="button"
            onClick={() => issues.refetch()}
            className="mt-3 rounded-md border border-line bg-paper px-3 py-2 text-sm font-medium hover:border-potato"
          >
            重试
          </button>
        </div>
      ) : null}

      <div className="mt-8 grid gap-5 lg:grid-cols-3">
        <Section
          title="轮到你"
          hint="等待你处理的成员回合"
          issues={yourTurn}
          slug={slug}
          loading={issues.isPending}
          empty="现在没有等你接手的活。"
        />
        <Section
          title="进行中"
          hint="智能体正在执行或等待审核"
          issues={moving}
          slug={slug}
          loading={issues.isPending}
          empty="暂时没有智能体接棒。"
        />
        <Section
          title="停住了"
          hint="需要你决策的停住回合"
          issues={cooling}
          slug={slug}
          loading={issues.isPending}
          empty="没有停住的路线。"
        />
      </div>

      <section className="mt-10">
        <div className="flex items-baseline justify-between">
          <h2 className="font-display text-xl font-semibold">最近完成</h2>
          <span className="font-mono text-[10px] uppercase tracking-wider text-ink-muted">
            最近 {recentlyDone.length} 条
          </span>
        </div>
        {recentlyDone.length === 0 ? (
          <p className="mt-3 text-sm text-ink-muted">
            还没有完成的路线。第一条跑完的接力会出现在这里。
          </p>
        ) : (
          <ul className="mt-3 grid gap-3 md:grid-cols-3">
            {recentlyDone.map((issue) => (
              <li key={issue.id}>
                <Link
                  href={`/w/${slug}/issues/${issue.id}`}
                  className="block rounded-lg border border-line bg-paper-raised p-4 hover:border-potato"
                >
                  <p className="truncate font-medium">{issue.title}</p>
                  <p className="mt-1 text-xs text-ink-muted">
                    {issue.turn_count} 棒 · 完成于{" "}
                    {formatDateTime(issue.updated_at)}
                  </p>
                </Link>
              </li>
            ))}
          </ul>
        )}
      </section>
    </div>
  );
}

function Section({
  title,
  hint,
  issues,
  slug,
  loading,
  empty,
}: {
  title: string;
  hint: string;
  issues: IssueSummary[];
  slug: string;
  loading: boolean;
  empty: string;
}) {
  return (
    <section className="rounded-lg border border-line bg-paper-raised">
      <div className="border-b border-line px-4 py-3">
        <div className="flex items-center justify-between">
          <h2 className="font-display text-lg font-semibold">{title}</h2>
          <span className="font-mono text-xs text-ink-muted">
            {issues.length}
          </span>
        </div>
        <p className="mt-0.5 text-xs text-ink-muted">{hint}</p>
      </div>
      <div className="p-3">
        {loading ? (
          <div className="space-y-2" aria-busy="true">
            <div className="h-20 animate-pulse rounded bg-line/40" />
            <div className="h-20 animate-pulse rounded bg-line/40" />
          </div>
        ) : issues.length === 0 ? (
          <p className="px-1 py-4 text-sm text-ink-muted">{empty}</p>
        ) : (
          <ul className="space-y-2">
            {issues.map((issue) => (
              <li key={issue.id}>
                <Link
                  href={`/w/${slug}/issues/${issue.id}`}
                  className="block rounded-md border border-line bg-paper p-3 hover:border-potato"
                >
                  <p className="truncate text-sm font-medium">{issue.title}</p>
                  {issue.current_turn ? (
                    <div className="mt-2 flex items-center gap-2">
                      <HolderAvatar
                        kind={issue.current_turn.holder_kind}
                        label={issue.current_turn.holder_label}
                        color={issue.current_turn.holder_color}
                        size="sm"
                      />
                      <div className="min-w-0 flex-1">
                        <p className="truncate text-xs text-ink-muted">
                          {issue.current_turn.state === "waiting"
                            ? waitingLabel(issue.current_turn.waiting_reason)
                            : `${issue.current_turn.holder_label} · ${issue.current_turn.title}`}
                        </p>
                      </div>
                      <TurnStateBadge state={issue.current_turn.state} />
                    </div>
                  ) : null}
                </Link>
              </li>
            ))}
          </ul>
        )}
      </div>
    </section>
  );
}
