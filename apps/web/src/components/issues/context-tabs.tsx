"use client";

import { useState } from "react";
import type { IssueDetail } from "@/lib/api/types";
import {
  formatDateTime,
  issueStatusLabel,
  progressLabel,
  verbLabel,
} from "@/lib/issues";
import { CommentThread } from "@/components/issues/comment-thread";

type Tab = "handoff" | "comments" | "activity" | "details";

type ContextTabsProps = {
  detail: IssueDetail;
  slug: string;
  userId: string;
  role: string;
};

export function ContextTabs({ detail, slug, userId, role }: ContextTabsProps) {
  const [tab, setTab] = useState<Tab>("handoff");
  const done = detail.turns.filter((turn) => turn.state === "done").length;
  const handoff = detail.latest_handoff;

  return (
    <aside className="min-w-0">
      <div
        role="tablist"
        aria-label="任务上下文"
        className="flex gap-1 rounded-md border border-line bg-paper-raised p-1"
      >
        {(
          [
            ["handoff", "交接"],
            ["comments", "讨论"],
            ["activity", "动态"],
            ["details", "详情"],
          ] as const
        ).map(([key, label]) => (
          <button
            key={key}
            type="button"
            role="tab"
            id={`tab-${key}`}
            aria-selected={tab === key}
            aria-controls={`panel-${key}`}
            onClick={() => setTab(key)}
            className={
              tab === key
                ? "flex-1 rounded bg-paper px-3 py-1.5 text-sm font-medium text-ink"
                : "flex-1 rounded px-3 py-1.5 text-sm text-ink-muted hover:text-ink"
            }
          >
            {label}
          </button>
        ))}
      </div>

      <div
        role="tabpanel"
        id={`panel-${tab}`}
        aria-labelledby={`tab-${tab}`}
        className="mt-3 rounded-lg border border-line bg-paper-raised p-4"
      >
        {tab === "handoff" ? (
          handoff ? (
            <div className="space-y-3 text-sm leading-relaxed">
              <div>
                <p className="font-mono text-[10px] uppercase tracking-wider text-ink-muted">
                  摘要
                </p>
                <p className="mt-1">{handoff.summary}</p>
              </div>
              {handoff.next_brief ? (
                <div>
                  <p className="font-mono text-[10px] uppercase tracking-wider text-ink-muted">
                    下一棒说明
                  </p>
                  <p className="mt-1 text-ink-muted">{handoff.next_brief}</p>
                </div>
              ) : null}
              {handoff.open_questions.length > 0 ? (
                <div>
                  <p className="font-mono text-[10px] uppercase tracking-wider text-ink-muted">
                    未决问题
                  </p>
                  <ul className="mt-1 list-disc space-y-1 pl-4 text-ink-muted">
                    {handoff.open_questions.map((question) => (
                      <li key={question}>{question}</li>
                    ))}
                  </ul>
                </div>
              ) : null}
              <p className="font-mono text-[10px] uppercase tracking-wider text-ink-muted">
                {handoff.author_kind === "agent" ? "智能体交接" : "成员交接"} ·{" "}
                {formatDateTime(handoff.created_at)} ·{" "}
                {handoff.accepted_at ? "已接受" : "待审核"}
              </p>
            </div>
          ) : (
            <p className="text-sm text-ink-muted">
              还没有交接。第一棒交棒或通过审核后，这里会出现记录。
            </p>
          )
        ) : null}

        {tab === "comments" ? (
          <CommentThread
            slug={slug}
            issueId={detail.issue.id}
            userId={userId}
            role={role}
            active={tab === "comments"}
          />
        ) : null}

        {tab === "activity" ? (
          detail.activities.length > 0 ? (
            <ol className="space-y-3">
              {detail.activities.map((activity) => (
                <li key={activity.id} className="flex gap-3 text-sm">
                  <span
                    aria-hidden="true"
                    className="mt-1 h-1.5 w-1.5 shrink-0 rounded-full bg-potato"
                  />
                  <div className="min-w-0">
                    <p className="leading-snug">
                      <span className="font-medium">
                        {activity.actor_label || activity.actor_kind}
                      </span>{" "}
                      <span className="text-ink-muted">
                        {verbLabel(activity.verb)}
                      </span>
                    </p>
                    <p className="font-mono text-[10px] uppercase tracking-wider text-ink-muted">
                      {formatDateTime(activity.created_at)}
                    </p>
                  </div>
                </li>
              ))}
            </ol>
          ) : (
            <p className="text-sm text-ink-muted">还没有动态记录。</p>
          )
        ) : null}

        {tab === "details" ? (
          <dl className="space-y-3 text-sm">
            <div>
              <dt className="font-mono text-[10px] uppercase tracking-wider text-ink-muted">
                任务 ID
              </dt>
              <dd className="mt-0.5 break-all font-mono text-xs">
                {detail.issue.id}
              </dd>
            </div>
            <div>
              <dt className="font-mono text-[10px] uppercase tracking-wider text-ink-muted">
                创建时间
              </dt>
              <dd className="mt-0.5">
                {formatDateTime(detail.issue.created_at)}
              </dd>
            </div>
            <div>
              <dt className="font-mono text-[10px] uppercase tracking-wider text-ink-muted">
                路线
              </dt>
              <dd className="mt-0.5">
                {detail.turns.length} 棒 ·{" "}
                {progressLabel(done, detail.turns.length)}
              </dd>
            </div>
            <div>
              <dt className="font-mono text-[10px] uppercase tracking-wider text-ink-muted">
                状态
              </dt>
              <dd className="mt-0.5">
                {issueStatusLabel(detail.issue.status)}
              </dd>
            </div>
          </dl>
        ) : null}
      </div>
    </aside>
  );
}
