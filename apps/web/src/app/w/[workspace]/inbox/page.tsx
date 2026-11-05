"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useInbox } from "@/lib/hooks/collaboration";
import type { InboxItem } from "@/lib/api/types";
import { waitedFor } from "@/lib/issues";
import { buttonPrimaryClass, buttonSecondaryClass } from "@/components/ui/form";
import { waitingLabel } from "@/components/ui/turn-state-badge";

const sectionMeta = {
  review: {
    title: "待我审核",
    description: "智能体已交付，等你确认或退回。",
    dot: "bg-butter",
    badge: "bg-warning-soft text-[#865814]",
    badgeLabel: "待审核",
    action: "去审核",
    actionClass: "bg-paper-deep text-ink hover:bg-line",
  },
  mine: {
    title: "轮到我",
    description: "当前棒次由你承接。",
    dot: "bg-[#55ad88]",
    badge: "bg-teal-soft text-ember-strong",
    badgeLabel: "轮到我",
    action: "继续填写",
    actionClass: "bg-paper-deep text-ink hover:bg-line",
  },
  failed: {
    title: "需要处理",
    description: "执行失败或重试次数已用尽。",
    dot: "bg-[#e47a71]",
    badge: "bg-danger-soft text-danger",
    badgeLabel: "失败",
    action: "查看失败",
    actionClass: "bg-danger-soft text-danger hover:bg-danger-soft/70",
  },
  offline: {
    title: "运行时离线",
    description: "机器离线或没有可用运行时。",
    dot: "bg-[#82959b]",
    badge: "bg-paper-deep text-ink-muted",
    badgeLabel: "离线",
    action: "查看机器",
    actionClass: "bg-paper-deep text-ink hover:bg-line",
  },
} as const;

const sections = ["review", "mine", "failed", "offline"] as const;

export default function InboxPage() {
  const params = useParams<{ workspace: string }>();
  const slug = params.workspace;
  const inbox = useInbox(slug);
  const counts = inbox.data?.counts ?? {
    review: 0,
    mine: 0,
    failed: 0,
    offline: 0,
  };
  const items = inbox.data?.items ?? [];
  const total = sections.reduce((sum, kind) => sum + (counts[kind] ?? 0), 0);

  return (
    <div className="hp-rise">
      <div className="flex flex-wrap items-end justify-between gap-7">
        <div>
          <h1 className="max-w-[900px] overflow-hidden font-display text-[clamp(36px,4vw,52px)] font-medium leading-[1.08] tracking-[-0.045em]">
            <span className="hp-title-reveal">
              {total > 0 ? `先处理这 ${total} 件。` : "我的回合"}
            </span>
          </h1>
          <p className="mt-3.5 max-w-[650px] text-base leading-[1.65] text-ink-muted">
            这里只放现在需要你处理的事情：待审核、轮到你、失败和离线。处理完一件，它就离开这个列表。
          </p>
        </div>
        <Link
          href={`/w/${slug}`}
          className="inline-flex min-h-[42px] items-center justify-center rounded-[10px] bg-paper-deep px-4 py-2.5 text-sm font-semibold text-ink transition-colors hover:bg-line"
        >
          回到总览
        </Link>
      </div>

      {inbox.isError ? (
        <div className="mt-6 rounded-[18px] bg-paper-raised p-6">
          <h2 className="text-lg font-semibold">队列加载失败。</h2>
          <p className="mt-1 text-sm text-ink-muted">
            你的回合暂时没有取回来。路线和交接包都没有丢失，刷新后继续。
          </p>
          <button
            type="button"
            className={`${buttonPrimaryClass} mt-4`}
            onClick={() => inbox.refetch()}
          >
            重新加载
          </button>
        </div>
      ) : inbox.isPending ? (
        <div className="mt-8" aria-busy="true">
          <div className="h-4 w-36 animate-pulse rounded bg-paper-deep" />
          <div className="mt-6 h-[210px] animate-pulse rounded-[20px] bg-paper-raised" />
          <div className="mt-4 h-[130px] animate-pulse rounded-[20px] bg-paper-raised" />
          <div className="mt-4 h-[130px] animate-pulse rounded-[20px] bg-paper-raised" />
          <p className="mt-4 text-[13px] text-ink-muted">
            正在读取你的队列，不会闪烁或显示半截内容。
          </p>
        </div>
      ) : total === 0 ? (
        <div className="mt-7 flex flex-col items-center rounded-[24px] bg-paper-raised px-6 py-16 text-center">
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
              <path d="m5 12 4 4L19 6" />
            </svg>
          </span>
          <h2 className="mt-5 font-display text-2xl font-medium tracking-[-0.03em]">
            现在没有轮到你的事情。
          </h2>
          <p className="mt-2 max-w-[470px] text-base leading-[1.65] text-ink-muted">
            没有待审核、没有失败、没有离线在等你。智能体推进到需要你的那一棒时，它会出现在这里并通知你。
          </p>
          <div className="mt-6 flex flex-wrap justify-center gap-2">
            <Link href={`/w/${slug}`} className={buttonPrimaryClass}>
              回到总览
            </Link>
            <Link href={`/w/${slug}/issues`} className={buttonSecondaryClass}>
              看看正在运行的路线
            </Link>
          </div>
        </div>
      ) : (
        <>
          <div className="mt-5 flex flex-wrap gap-2" aria-label="按分区跳转">
            {sections.map((kind) => {
              const meta = sectionMeta[kind];
              return (
                <a
                  key={kind}
                  href={`#inbox-${kind}`}
                  className="inline-flex min-h-[38px] items-center gap-2 rounded-full bg-paper-raised px-3.5 py-2 text-[13px] font-semibold transition-colors hover:bg-teal-soft"
                >
                  <span
                    className={`h-[7px] w-[7px] rounded-full ${meta.dot}`}
                  />
                  {meta.title}
                  <span className="font-medium text-ink-muted">
                    {counts[kind] ?? 0}
                  </span>
                </a>
              );
            })}
          </div>

          {sections.map((kind) => {
            const meta = sectionMeta[kind];
            const sectionItems = items.filter((item) => item.kind === kind);
            return (
              <section
                key={kind}
                id={`inbox-${kind}`}
                className="mt-5 scroll-mt-24 rounded-[24px] bg-paper-raised px-6 pb-3.5 pt-[22px] max-sm:px-4"
              >
                <div className="flex flex-wrap items-baseline justify-between gap-2">
                  <h2 className="flex items-center gap-2.5 text-[18px] font-semibold tracking-[-0.02em]">
                    {meta.title}
                    <span className="text-[13px] font-medium text-ink-muted">
                      {sectionItems.length} 件
                    </span>
                  </h2>
                  <p className="text-right text-[13px] text-ink-muted">
                    {meta.description}
                  </p>
                </div>
                <div className="mt-2">
                  {sectionItems.length === 0 ? (
                    <p className="py-6 text-sm text-ink-muted">
                      这里暂时是空的。
                    </p>
                  ) : (
                    sectionItems.map((item, index) => (
                      <InboxRow
                        key={`${item.kind}-${item.turn_id}`}
                        item={item}
                        slug={slug}
                        meta={meta}
                        first={index === 0}
                      />
                    ))
                  )}
                </div>
              </section>
            );
          })}
        </>
      )}
    </div>
  );
}

function inboxWhy(item: InboxItem) {
  if (item.kind === "review") {
    return `${item.holder_label} 已交付交接包，等你确认或退回。`;
  }
  if (item.kind === "mine") {
    return "当前这一棒由你承接，补齐摘要后交给下一棒。";
  }
  if (item.kind === "failed") {
    return `${waitingLabel(item.waiting_reason)}。运行日志和部分产物已保留，可以重试或改派。`;
  }
  return `${waitingLabel(item.waiting_reason)}。机器恢复后这一棒会自动继续，也可以现在改派。`;
}

function InboxRow({
  item,
  slug,
  meta,
  first,
}: {
  item: InboxItem;
  slug: string;
  meta: (typeof sectionMeta)[keyof typeof sectionMeta];
  first: boolean;
}) {
  const href =
    item.kind === "offline"
      ? `/w/${slug}/runtimes`
      : `/w/${slug}/issues/${item.issue_id}`;

  return (
    <div
      className={`grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-[18px] gap-y-1 py-3.5 max-sm:grid-cols-1 ${
        first ? "" : "border-t border-line"
      }`}
    >
      <div className="min-w-0">
        <div className="flex min-w-0 flex-wrap items-center gap-2.5">
          <span className="whitespace-nowrap text-[13px] text-ink-muted">
            #{item.issue_id.slice(0, 8)}
          </span>
          <Link
            href={`/w/${slug}/issues/${item.issue_id}`}
            className="min-w-0 truncate text-[15px] font-semibold hover:text-ember-strong"
          >
            {item.issue_title}
          </Link>
          <span
            className={`inline-flex items-center rounded-full px-2.5 py-1 text-[13px] font-medium ${meta.badge}`}
          >
            {meta.badgeLabel}
          </span>
        </div>
        <p className="mt-1.5 text-[13px] leading-[1.6] text-ink-muted">
          {inboxWhy(item)}
        </p>
        <p className="mt-1.5 flex flex-wrap gap-x-1.5 text-[13px] text-[#52666e]">
          <span>第 {item.position} 棒</span>
          <span>· {item.turn_title || "未命名回合"}</span>
          <span>· 负责人 {item.holder_label}</span>
          <span>· {waitedFor(item.updated_at)}</span>
        </p>
      </div>
      <Link
        href={href}
        className={`inline-flex min-h-[34px] items-center justify-center justify-self-end rounded-[10px] px-3.5 py-1.5 text-[13px] font-semibold max-sm:justify-self-start ${meta.actionClass}`}
      >
        {meta.action}
      </Link>
    </div>
  );
}
