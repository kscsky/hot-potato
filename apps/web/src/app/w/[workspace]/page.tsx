"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import type { IssueSummary } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { useDashboardIssues, useRuntimes } from "@/lib/hooks/workspace-data";
import { useInbox, useNotifications } from "@/lib/hooks/collaboration";
import {
  useKnowledge,
  usePlaybooks,
  useRepositories,
} from "@/lib/hooks/platform";
import { issueStatusLabel, relativeTime, waitedFor } from "@/lib/issues";
import { HolderAvatar } from "@/components/ui/holder-avatar";
import { TurnStateBadge, waitingLabel } from "@/components/ui/turn-state-badge";

const kindLabels: Record<string, string> = {
  turn_assigned: "轮到你",
  review_ready: "待审核",
  run_failed: "运行失败",
  comment_created: "新评论",
};

export default function WorkspaceOverviewPage() {
  const params = useParams<{ workspace: string }>();
  const slug = params.workspace;
  const me = useMe();
  const issues = useDashboardIssues(slug);
  const inbox = useInbox(slug);
  const notifications = useNotifications(slug);
  const runtimes = useRuntimes(slug);
  const repositories = useRepositories(slug);
  const playbooks = usePlaybooks(slug);
  const knowledge = useKnowledge(slug, "");

  const items = issues.data?.issues ?? [];
  const userId = me.data?.user.id ?? "";
  const counts = inbox.data?.counts ?? {
    review: 0,
    mine: 0,
    failed: 0,
    offline: 0,
  };

  const reviewIssues = items.filter(
    (issue) => issue.current_turn?.state === "review",
  );
  const actionQueue = items
    .filter((issue) => {
      const turn = issue.current_turn;
      if (!turn) return false;
      if (turn.state === "ready") {
        return turn.holder_kind === "member" && turn.holder_id === userId;
      }
      return ["review", "running", "waiting"].includes(turn.state);
    })
    .sort((a, b) => queueRank(a) - queueRank(b))
    .slice(0, 6);

  const runtimeList = runtimes.data?.runtimes ?? [];
  const offlineRuntimes = runtimeList.filter(
    (runtime) => !runtime.online,
  ).length;
  const onlineRuntimes = runtimeList.length - offlineRuntimes;

  const totalActionable =
    (counts.review ?? 0) + (counts.mine ?? 0) + (counts.failed ?? 0);
  const allQuiet = !inbox.isPending && totalActionable === 0;
  const oldestReview = reviewIssues.reduce<string | null>((oldest, issue) => {
    if (!oldest) return issue.updated_at;
    return new Date(issue.updated_at) < new Date(oldest)
      ? issue.updated_at
      : oldest;
  }, null);

  const stats = [
    {
      label: "轮到我",
      value: String(counts.mine ?? 0),
      foot: `${counts.review ?? 0} 条等待审核`,
      tone: "butter",
    },
    {
      label: "待审核",
      value: String(counts.review ?? 0),
      foot: oldestReview
        ? `最久已等 ${waitedFor(oldestReview).replace("已等 ", "")}`
        : "没有等待审核的交接",
      tone: "ember",
    },
    {
      label: "需要处理",
      value: String((counts.failed ?? 0) + (counts.offline ?? 0)),
      foot: `${counts.failed ?? 0} 条失败 · ${counts.offline ?? 0} 条离线`,
      tone: "danger",
    },
    {
      label: "在线机器",
      value: runtimeList.length
        ? `${onlineRuntimes}/${runtimeList.length}`
        : "—",
      foot: runtimeList.length
        ? offlineRuntimes > 0
          ? `${offlineRuntimes} 台离线`
          : "全部在线"
        : "还没有接入运行时",
      tone: "leaf",
    },
  ];

  return (
    <div className="hp-rise">
      <div className="flex flex-wrap items-end justify-between gap-7">
        <div>
          <h1 className="max-w-[900px] overflow-hidden font-display text-[clamp(36px,4vw,52px)] font-medium leading-[1.08] tracking-[-0.045em]">
            <span className="hp-title-reveal">
              {allQuiet ? "现在没有待处理的任务。" : "现在需要你拍板。"}
            </span>
          </h1>
          <p className="mt-3.5 max-w-[650px] text-base leading-[1.65] text-ink-muted">
            {allQuiet
              ? "没有等待决策的回合。可以发起一条路线，或查看全部任务。"
              : "只看三类：轮到你的回合、智能体正在推进的回合，以及带着原因停住的路线。"}
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          <Link
            href={`/w/${slug}/issues/new`}
            className="inline-flex min-h-[42px] items-center justify-center rounded-[10px] bg-ember px-4 py-2.5 text-sm font-semibold text-white transition-colors hover:bg-ember-strong"
          >
            发起接力
          </Link>
          <Link
            href={`/w/${slug}/issues`}
            className="inline-flex min-h-[42px] items-center justify-center rounded-[10px] bg-paper-deep px-4 py-2.5 text-sm font-semibold text-ink transition-colors hover:bg-line"
          >
            全部任务
          </Link>
        </div>
      </div>

      <div className="mt-8 grid grid-cols-2 gap-1 rounded-[18px] bg-[#e8edef] p-[5px] xl:grid-cols-[1.12fr_repeat(3,minmax(0,1fr))]">
        {stats.map((stat, index) => (
          <div
            key={stat.label}
            className={`min-h-[132px] rounded-[14px] px-6 py-5 max-sm:min-h-[118px] max-sm:px-[17px] max-sm:py-4 ${
              index === 0
                ? "col-span-2 bg-slate text-[#f2f8f7] sm:col-span-1 xl:col-span-1"
                : index === 3
                  ? "col-span-2 sm:col-span-1 xl:col-span-1"
                  : ""
            } ${index === 0 ? "" : "bg-paper-raised"}`}
          >
            <p
              className={`text-sm font-medium ${
                index === 0 ? "text-[#b4c6cb]" : "text-ink-muted"
              }`}
            >
              {stat.label}
            </p>
            <p className="mt-1.5 font-display text-[42px] font-medium leading-[1.1] tracking-[-0.045em]">
              {issues.isPending || inbox.isPending ? "…" : stat.value}
            </p>
            <p
              className={`mt-2.5 flex items-center gap-1.5 text-[13px] ${
                index === 0 ? "text-[#b4c6cb]" : "text-ink-muted"
              }`}
            >
              <span
                className={`h-[7px] w-[7px] shrink-0 rounded-full ${
                  stat.tone === "butter"
                    ? "bg-butter"
                    : stat.tone === "danger"
                      ? "bg-[#e47a71]"
                      : stat.tone === "leaf"
                        ? "bg-[#55ad88]"
                        : "bg-ember"
                }`}
              />
              {stat.foot}
            </p>
          </div>
        ))}
      </div>

      {issues.isError ? (
        <div className="mt-6 rounded-[18px] bg-paper-raised p-6">
          <p className="text-ink-muted">
            总览加载失败。你的任务和运行都没有丢失。
          </p>
          <button
            type="button"
            onClick={() => issues.refetch()}
            className="mt-3 rounded-[10px] bg-ember px-4 py-2.5 text-sm font-semibold text-white hover:bg-ember-strong"
          >
            重新加载
          </button>
        </div>
      ) : null}

      <div className="mt-6 grid gap-5 xl:grid-cols-[minmax(0,1fr)_330px]">
        <section className="min-w-0 rounded-[18px] bg-paper-raised">
          <div className="flex items-center justify-between gap-3 px-[22px] pb-3.5 pt-5">
            <h2 className="text-base font-semibold">需要你处理的回合</h2>
            <Link
              href={`/w/${slug}/issues`}
              className="text-[13px] font-medium text-ember-strong hover:underline"
            >
              查看全部 {items.length || 0} 条
            </Link>
          </div>

          {issues.isPending ? (
            <div
              className="flex flex-col gap-1.5 px-2.5 pb-2.5"
              aria-busy="true"
            >
              {[0, 1, 2].map((index) => (
                <div
                  key={index}
                  className="h-[100px] animate-pulse rounded-[12px] bg-paper-deep"
                />
              ))}
            </div>
          ) : actionQueue.length === 0 ? (
            <div className="flex flex-col items-center px-6 py-14 text-center">
              <span className="inline-flex h-14 w-14 items-center justify-center rounded-[18px] bg-teal-soft text-ember-strong">
                <svg
                  aria-hidden="true"
                  viewBox="0 0 24 24"
                  className="h-6 w-6"
                  fill="none"
                  stroke="currentColor"
                  strokeWidth="1.7"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                >
                  <path d="M5 12h14" />
                  <path d="m13 6 6 6-6 6" />
                </svg>
              </span>
              <h3 className="mt-4 font-display text-xl font-medium tracking-[-0.03em]">
                现在没有等你接手的回合。
              </h3>
              <p className="mt-2 max-w-md text-sm leading-relaxed text-ink-muted">
                新的交接到达时会出现在这里。也可以在全部任务里查看正在推进的路线。
              </p>
              <div className="mt-5 flex flex-wrap justify-center gap-2">
                <Link
                  href={`/w/${slug}/issues/new`}
                  className="rounded-[10px] bg-ember px-4 py-2.5 text-sm font-semibold text-white hover:bg-ember-strong"
                >
                  发起接力
                </Link>
                <Link
                  href={`/w/${slug}/issues`}
                  className="rounded-[10px] bg-paper-deep px-4 py-2.5 text-sm font-semibold hover:bg-line"
                >
                  全部任务
                </Link>
              </div>
            </div>
          ) : (
            <div className="flex flex-col gap-1.5 px-2.5 pb-2.5">
              {actionQueue.map((issue, index) => (
                <QueueRow
                  key={issue.id}
                  issue={issue}
                  slug={slug}
                  first={index === 0}
                  userId={userId}
                />
              ))}
            </div>
          )}
        </section>

        <div className="flex min-w-0 flex-col gap-3">
          <section className="rounded-[18px] bg-paper-raised">
            <div className="flex items-center justify-between gap-3 px-[22px] pb-2.5 pt-[18px]">
              <h2 className="text-base font-semibold">最近活动</h2>
              <span className="text-[11px] font-medium tracking-[0.08em] text-ink-muted">
                LIVE
              </span>
            </div>
            <div className="flex flex-col gap-4 px-[22px] pb-[22px] pt-2">
              {notifications.isPending ? (
                <p className="text-sm text-ink-muted">正在读取活动…</p>
              ) : (notifications.data?.notifications.length ?? 0) === 0 ? (
                <p className="text-sm text-ink-muted">暂时没有新活动。</p>
              ) : (
                notifications.data?.notifications
                  .slice(0, 5)
                  .map((notification) => {
                    const body = (
                      <>
                        <span className="mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-teal-soft text-[12px] font-semibold text-ink">
                          {(notification.actor_label || "系").slice(0, 1)}
                        </span>
                        <span className="min-w-0 text-sm leading-[1.5] text-ink-muted">
                          <span className="font-semibold text-ink">
                            {notification.actor_label || "系统"}
                          </span>{" "}
                          {kindLabels[notification.kind] ?? notification.kind}
                          {notification.issue_title
                            ? ` · ${notification.issue_title}`
                            : ""}
                          <time className="mt-1 block text-[13px] text-[#718188]">
                            {relativeTime(notification.created_at)}
                          </time>
                        </span>
                      </>
                    );
                    return notification.issue_id ? (
                      <Link
                        key={notification.id}
                        href={`/w/${slug}/issues/${notification.issue_id}`}
                        className="flex gap-2.5 hover:opacity-80"
                      >
                        {body}
                      </Link>
                    ) : (
                      <div key={notification.id} className="flex gap-2.5">
                        {body}
                      </div>
                    );
                  })
              )}
            </div>
          </section>

          <section className="rounded-[18px] bg-slate p-[22px] text-[#eef5f5]">
            <h2 className="text-base font-semibold">快捷入口</h2>
            <div className="mt-3 h-1.5 rounded-full bg-[#2c444c]" />
            <div className="mt-2 flex flex-col">
              <QuickRow
                label="团队记忆"
                value={`${knowledge.data?.entries.length ?? 0} 条 · 检索`}
                href={`/w/${slug}/knowledge`}
              />
              <QuickRow
                label="仓库"
                value={`${repositories.data?.repositories.length ?? 0} 个仓库`}
                href={`/w/${slug}/repositories`}
              />
              <QuickRow
                label="运行时"
                value={
                  runtimeList.length
                    ? `${onlineRuntimes}/${runtimeList.length} 在线`
                    : "尚未接入"
                }
                href={`/w/${slug}/runtimes`}
              />
              <QuickRow
                label="路线模板"
                value={`${playbooks.data?.playbooks.length ?? 0} 个模板`}
                href={`/w/${slug}/playbooks`}
              />
            </div>
          </section>
        </div>
      </div>
    </div>
  );
}

function queueRank(issue: IssueSummary) {
  const state = issue.current_turn?.state;
  if (state === "ready") return 0;
  if (state === "review") return 1;
  if (state === "waiting") return 2;
  return 3;
}

function queueWhy(issue: IssueSummary) {
  const turn = issue.current_turn;
  if (!turn) return "暂无进行中的回合";
  if (turn.state === "ready") return "轮到你接手这一棒";
  if (turn.state === "review") return `${turn.holder_label} 已交付，等待审核`;
  if (turn.state === "running") return `${turn.holder_label} 正在执行这一棒`;
  if (turn.state === "waiting") return waitingLabel(turn.waiting_reason);
  return issueStatusLabel(issue.status);
}

function QueueRow({
  issue,
  slug,
  first,
  userId,
}: {
  issue: IssueSummary;
  slug: string;
  first: boolean;
  userId: string;
}) {
  const turn = issue.current_turn;
  if (!turn) return null;
  return (
    <Link
      href={`/w/${slug}/issues/${issue.id}`}
      className={`flex min-h-[100px] items-start gap-3 rounded-[12px] px-4 py-[17px] transition-all hover:translate-x-[3px] ${
        first
          ? "bg-teal-soft hover:bg-[#d6eae7]"
          : "bg-[#f5f7f8] hover:bg-[#e8efef]"
      }`}
    >
      <HolderAvatar
        kind={turn.holder_kind}
        label={turn.holder_label}
        color={turn.holder_color}
        size="md"
        className="mt-0.5"
      />
      <div className="min-w-0 flex-1">
        <p className="text-[15px] font-semibold leading-[1.45] break-words">
          {issue.title}
        </p>
        <p className="mt-1 text-sm text-ink-muted">{queueWhy(issue)}</p>
        <p className="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 text-[13px] text-[#52666e]">
          <span>#{issue.id.slice(0, 8)}</span>
          <span>· {waitedFor(issue.updated_at)}</span>
          <span>· 负责人 {turn.holder_label}</span>
        </p>
      </div>
      <TurnStateBadge
        state={turn.state}
        isCurrentHolder={
          turn.holder_kind === "member" && turn.holder_id === userId
        }
      />
    </Link>
  );
}

function QuickRow({
  label,
  value,
  href,
}: {
  label: string;
  value: string;
  href: string;
}) {
  return (
    <Link
      href={href}
      className="flex items-center justify-between gap-3 border-t border-[#2c444c] py-2.5 text-sm first:border-t-0 hover:text-white"
    >
      <span className="text-[#c1d0d4]">{label}</span>
      <span className="text-[13px] text-[#a9bdc2]">{value}</span>
    </Link>
  );
}
