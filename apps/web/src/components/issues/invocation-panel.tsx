"use client";

import Link from "next/link";
import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { Invocation } from "@/lib/api/types";
import { useInvocations } from "@/lib/hooks/platform-v2";
import { formatDateTime } from "@/lib/issues";
import {
  buttonGhostClass,
  buttonPrimaryClass,
  FormError,
} from "@/components/ui/form";
import { Pill } from "@/components/ui/platform";

type InvocationPanelProps = {
  slug: string;
  issueId: string;
  canPromote: boolean;
  promotableTurn: boolean;
  hasPlaybook: boolean;
  onRefresh: () => void;
};

const intentLabels: Record<string, string> = {
  answer: "只回答",
  promote_turn: "接手回合",
  create_issue: "新建任务",
};

const promotionLabels: Record<string, string> = {
  none: "",
  pending: "等待升级",
  applied: "已升级",
  rejected: "升级失败",
};

export function InvocationPanel({
  slug,
  issueId,
  canPromote,
  promotableTurn,
  hasPlaybook,
  onRefresh,
}: InvocationPanelProps) {
  const invocations = useInvocations(slug, issueId);
  const queryClient = useQueryClient();
  const [busyId, setBusyId] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const items = (invocations.data?.invocations ?? []).filter(
    (item) => item.source !== "chat" && item.source !== "clarify",
  );
  if (items.length === 0) return null;

  async function promote(
    invocation: Invocation,
    intent: "promote_turn" | "create_issue",
  ) {
    if (
      intent === "create_issue" &&
      !window.confirm(
        "用当前任务的路线模板新建一个任务？外部消息正文会作为任务说明。",
      )
    ) {
      return;
    }
    setBusyId(invocation.id);
    setError(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/invocations/${encodeURIComponent(invocation.id)}/promote`,
        { method: "POST", body: { intent } },
      );
      await queryClient.invalidateQueries({
        queryKey: ["invocations", slug, issueId],
      });
      onRefresh();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "升级失败，请重试。");
    } finally {
      setBusyId(null);
    }
  }

  return (
    <section
      aria-labelledby="invocations-title"
      className="mt-4 overflow-hidden rounded-[18px] bg-paper-raised"
    >
      <div className="flex items-center justify-between gap-3 border-b border-line px-6 py-4">
        <div>
          <h2 id="invocations-title" className="text-base font-semibold">
            旁路调用
          </h2>
          <p className="mt-0.5 text-[12px] text-ink-muted">
            评论或外部消息触发的智能体回答，默认不推进路线。
          </p>
        </div>
        <span className="text-[13px] text-ink-muted">{items.length} 次</span>
      </div>
      {error ? (
        <div className="px-6 pt-3">
          <FormError>{error}</FormError>
        </div>
      ) : null}
      <ul className="divide-y divide-line px-2">
        {items.slice(0, 8).map((invocation) => {
          const canUpgrade =
            canPromote &&
            invocation.status === "done" &&
            invocation.promotion_status === "none";
          return (
            <li key={invocation.id} className="px-4 py-3.5">
              <div className="flex flex-wrap items-center gap-2">
                <strong className="text-[13px]">
                  {invocation.agent_name || "智能体"}
                </strong>
                <Pill tone="info">
                  {intentLabels[invocation.intent] ?? invocation.intent}
                </Pill>
                <Pill tone={invocation.status === "failed" ? "warn" : "ok"}>
                  {invocation.status}
                </Pill>
                {promotionLabels[invocation.promotion_status] ? (
                  <Pill
                    tone={
                      invocation.promotion_status === "rejected"
                        ? "warn"
                        : "muted"
                    }
                  >
                    {promotionLabels[invocation.promotion_status]}
                  </Pill>
                ) : null}
                <span className="text-[11px] text-ink-muted">
                  {invocation.source} · {formatDateTime(invocation.created_at)}
                </span>
              </div>
              <p className="mt-1.5 line-clamp-2 whitespace-pre-wrap text-[13px] text-ink-muted">
                {invocation.prompt}
              </p>
              {invocation.result_comment_id ? (
                <Link
                  href={`#comment-${invocation.result_comment_id}`}
                  className="mt-1 inline-block text-[12px] font-medium text-ember-strong"
                >
                  查看回答 →
                </Link>
              ) : null}
              {invocation.promoted_issue_id ? (
                <Link
                  href={`/w/${slug}/issues/${invocation.promoted_issue_id}`}
                  className="mt-1 ml-3 inline-block text-[12px] font-medium text-ember-strong"
                >
                  打开新任务 →
                </Link>
              ) : null}
              {invocation.promotion_error ? (
                <p className="mt-1 text-[12px] text-danger">
                  {invocation.promotion_error}
                </p>
              ) : null}
              {canUpgrade ? (
                <div className="mt-2 flex flex-wrap gap-2">
                  {promotableTurn ? (
                    <button
                      type="button"
                      onClick={() => promote(invocation, "promote_turn")}
                      disabled={busyId === invocation.id}
                      className={buttonPrimaryClass}
                    >
                      {busyId === invocation.id ? "升级中…" : "升级为下一棒"}
                    </button>
                  ) : null}
                  {hasPlaybook ? (
                    <button
                      type="button"
                      onClick={() => promote(invocation, "create_issue")}
                      disabled={busyId === invocation.id}
                      className={buttonGhostClass}
                    >
                      用回答新建任务
                    </button>
                  ) : null}
                </div>
              ) : null}
            </li>
          );
        })}
      </ul>
    </section>
  );
}
