"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useInbox } from "@/lib/hooks/collaboration";
import type { InboxItem } from "@/lib/api/types";
import { formatDateTime } from "@/lib/issues";
import { waitingLabel } from "@/components/ui/turn-state-badge";

const sections = [
  {
    kind: "review",
    title: "待我审核",
    description: "智能体已交付，等待你确认。",
  },
  { kind: "mine", title: "轮到我", description: "当前棒次由你承接。" },
  {
    kind: "failed",
    title: "需要处理",
    description: "执行失败或重试次数已用尽。",
  },
  {
    kind: "offline",
    title: "运行时离线",
    description: "机器离线或没有可用运行时。",
  },
] as const;

const kindStyles: Record<string, string> = {
  review: "border-butter bg-butter/15",
  mine: "border-leaf/40 bg-leaf/10",
  failed: "border-ember/50 bg-ember/10",
  offline: "border-line bg-paper",
};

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

  return (
    <div>
      <p className="font-mono text-[11px] uppercase tracking-[0.16em] text-potato">
        工作区
      </p>
      <h1 className="mt-2 font-display text-3xl font-semibold tracking-tight">
        我的回合。
      </h1>
      <p className="mt-2 max-w-2xl leading-relaxed text-ink-muted">
        这里只展示现在需要你处理的事情：待审核、轮到你、失败和离线。其他路线不会来打扰。
      </p>

      <div className="mt-6 flex flex-wrap gap-2">
        {sections.map((section) => (
          <span
            key={section.kind}
            className="rounded-full border border-line bg-paper-raised px-3 py-1 font-mono text-[11px] text-ink-muted"
          >
            {section.title} {counts[section.kind] ?? 0}
          </span>
        ))}
      </div>

      {inbox.isPending ? (
        <div className="mt-8 grid gap-4 md:grid-cols-2" aria-busy="true">
          <div className="h-32 animate-pulse rounded-lg bg-line/40" />
          <div className="h-32 animate-pulse rounded-lg bg-line/40" />
        </div>
      ) : inbox.isError ? (
        <div className="mt-8 rounded-lg border border-line bg-paper-raised p-6">
          <p className="text-ink-muted">Inbox 加载失败。</p>
          <button
            type="button"
            onClick={() => inbox.refetch()}
            className="mt-3 rounded-md border border-line bg-paper px-3 py-2 text-sm font-medium hover:border-potato"
          >
            重试
          </button>
        </div>
      ) : (
        <div className="mt-8 space-y-8">
          {sections.map((section) => {
            const items = (inbox.data?.items ?? []).filter(
              (item) => item.kind === section.kind,
            );
            return (
              <section key={section.kind}>
                <div className="flex flex-wrap items-baseline justify-between gap-2">
                  <h2 className="font-display text-xl font-semibold">
                    {section.title}
                  </h2>
                  <p className="text-sm text-ink-muted">
                    {section.description}
                  </p>
                </div>
                {items.length === 0 ? (
                  <p className="mt-3 rounded-lg border border-dashed border-line bg-paper-raised p-5 text-sm text-ink-muted">
                    这里暂时是空的。
                  </p>
                ) : (
                  <ul className="mt-3 grid gap-3">
                    {items.map((item) => (
                      <InboxCard
                        key={`${item.kind}-${item.turn_id}`}
                        item={item}
                        slug={slug}
                      />
                    ))}
                  </ul>
                )}
              </section>
            );
          })}
        </div>
      )}
    </div>
  );
}

function InboxCard({ item, slug }: { item: InboxItem; slug: string }) {
  return (
    <li
      className={`rounded-lg border p-4 ${
        kindStyles[item.kind] ?? kindStyles.offline
      }`}
    >
      <Link
        href={`/w/${slug}/issues/${item.issue_id}`}
        className="block hover:opacity-90"
      >
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="min-w-0">
            <p className="font-display text-lg font-semibold">
              {item.issue_title}
            </p>
            <p className="mt-0.5 text-sm text-ink-muted">
              第 {item.position} 棒 · {item.turn_title || "未命名回合"} ·{" "}
              {item.holder_label}
            </p>
          </div>
          <span className="font-mono text-[10px] uppercase tracking-wider text-ink-muted">
            {formatDateTime(item.updated_at)}
          </span>
        </div>
        {item.waiting_reason ? (
          <p className="mt-2 text-sm text-ink-muted">
            {waitingLabel(item.waiting_reason)}
          </p>
        ) : null}
      </Link>
    </li>
  );
}
