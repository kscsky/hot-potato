"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { IssueDetail } from "@/lib/api/types";
import { useRunCitations } from "@/lib/hooks/platform";
import {
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
  inputClass,
} from "@/components/ui/form";

type KnowledgePanelProps = {
  slug: string;
  detail: IssueDetail;
  canManage: boolean;
  onRefresh: () => void;
};

export function KnowledgePanel({
  slug,
  detail,
  canManage,
  onRefresh,
}: KnowledgePanelProps) {
  const queryClient = useQueryClient();
  const citations = useRunCitations(slug, detail.latest_run?.id);

  const [toggleBusy, setToggleBusy] = useState(false);
  const [depositOpen, setDepositOpen] = useState(false);
  const [title, setTitle] = useState(detail.issue.title);
  const [body, setBody] = useState(detail.latest_handoff?.summary ?? "");
  const [error, setError] = useState<string | null>(null);
  const [message, setMessage] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function toggleKnowledge() {
    setToggleBusy(true);
    setError(null);
    try {
      await apiFetch<IssueDetail>(
        `/api/workspaces/${encodeURIComponent(slug)}/issues/${encodeURIComponent(detail.issue.id)}`,
        {
          method: "PATCH",
          body: { knowledge_disabled: !detail.issue.knowledge_disabled },
        },
      );
      onRefresh();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "切换失败，请重试。");
    } finally {
      setToggleBusy(false);
    }
  }

  async function deposit() {
    setBusy(true);
    setError(null);
    setMessage(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/knowledge/deposit`,
        {
          method: "POST",
          body: {
            issue_id: detail.issue.id,
            run_id: detail.latest_run?.id ?? null,
            title,
            body,
          },
        },
      );
      await queryClient.invalidateQueries({ queryKey: ["knowledge", slug] });
      setMessage("已沉淀到团队记忆。");
      setDepositOpen(false);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "沉淀失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  const items = citations.data?.citations ?? [];
  const cited = items.filter((item) => item.cited).length;

  return (
    <section className="mt-5 rounded-lg border border-line bg-paper-raised p-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <p className="font-mono text-[10px] uppercase tracking-wider text-ink-muted">
            团队记忆
          </p>
          <p className="mt-1 text-sm">
            {detail.issue.knowledge_disabled
              ? "这个任务已关闭记忆注入。"
              : items.length > 0
                ? `本次运行带入 ${items.length} 条，引用了 ${cited} 条。`
                : "后续智能体运行会按标题与交接自动检索团队记忆。"}
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-3 text-sm">
          <button
            type="button"
            onClick={() => {
              setDepositOpen(!depositOpen);
              setError(null);
              setMessage(null);
            }}
            className="font-medium text-ink-muted underline decoration-line underline-offset-4 hover:text-ink"
          >
            沉淀为团队记忆
          </button>
          {canManage ? (
            <label className="flex items-center gap-2 text-ink-muted">
              <input
                type="checkbox"
                checked={detail.issue.knowledge_disabled}
                disabled={toggleBusy}
                onChange={toggleKnowledge}
              />
              关闭记忆注入
            </label>
          ) : null}
        </div>
      </div>

      {items.length > 0 ? (
        <details className="mt-3 text-sm">
          <summary className="cursor-pointer text-ink-muted">
            查看引用明细
          </summary>
          <ul className="mt-2 space-y-1">
            {items.map((item) => (
              <li key={item.entry_id} className="flex flex-wrap gap-2">
                <span className="font-mono text-[10px] uppercase tracking-wider text-potato">
                  [{item.label}]
                </span>
                <span>{item.title}</span>
                <span className="text-xs text-ink-muted">
                  {item.cited ? "已引用" : "已带入未引用"}
                </span>
              </li>
            ))}
          </ul>
        </details>
      ) : null}

      {message ? <p className="mt-3 text-sm text-leaf">{message}</p> : null}
      {error ? <FormError>{error}</FormError> : null}

      {depositOpen ? (
        <div className="mt-4 space-y-3 rounded-md border border-line bg-paper p-3">
          <div>
            <label
              htmlFor="deposit-title"
              className="block text-sm font-medium"
            >
              标题
            </label>
            <input
              id="deposit-title"
              value={title}
              onChange={(event) => setTitle(event.target.value)}
              maxLength={160}
              className={inputClass}
            />
          </div>
          <div>
            <label htmlFor="deposit-body" className="block text-sm font-medium">
              正文
            </label>
            <textarea
              id="deposit-body"
              value={body}
              onChange={(event) => setBody(event.target.value)}
              rows={5}
              maxLength={20000}
              className={inputClass}
            />
          </div>
          <div className="flex gap-2">
            <button
              type="button"
              className={buttonPrimaryClass}
              disabled={busy || title.trim() === "" || body.trim() === ""}
              onClick={deposit}
            >
              确认沉淀
            </button>
            <button
              type="button"
              className={buttonSecondaryClass}
              onClick={() => setDepositOpen(false)}
            >
              取消
            </button>
          </div>
        </div>
      ) : null}
    </section>
  );
}
