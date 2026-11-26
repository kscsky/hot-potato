"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { CitationsResponse, IssueDetail } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { useRunCitations } from "@/lib/hooks/platform";
import {
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
  inputClass,
} from "@/components/ui/form";
import { CitationReviewCard } from "@/components/knowledge/citation-review";
import { RetrievalTrace } from "@/components/knowledge/trust-ui";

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
  const me = useMe();
  const runID = detail.latest_run?.id;
  const citations = useRunCitations(slug, runID);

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
            run_id: runID ?? null,
            title,
            body,
          },
        },
      );
      await queryClient.invalidateQueries({ queryKey: ["knowledge", slug] });
      setMessage("已保存为知识草稿；发布后才会进入后续任务。");
      setDepositOpen(false);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "沉淀失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  function reviewed(response: CitationsResponse) {
    if (runID) {
      queryClient.setQueryData(["citations", slug, runID], response);
    }
    void queryClient.invalidateQueries({ queryKey: ["knowledge", slug] });
    void queryClient.invalidateQueries({
      queryKey: ["knowledge-citations", slug],
    });
  }

  const items = citations.data?.citations ?? [];
  const cited = items.filter((item) => item.effective_cited).length;
  const reviewItems = items.filter(
    (item) => item.needs_review || item.review_state !== "unreviewed",
  );
  const canReview = canManage || detail.issue.created_by === me.data?.user.id;
  const retrieval = citations.data?.retrieval;

  return (
    <section className="mt-5 rounded-[18px] bg-paper-raised p-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-base font-semibold">知识库</h2>
          <p className="mt-1 text-sm">
            {detail.issue.knowledge_disabled
              ? "这个任务已关闭知识注入；查询来源仍保留供复查。"
              : items.length > 0
                ? `本次运行带入 ${items.length} 条，有效引用 ${cited} 条。`
                : "后续智能体运行会按任务标题、描述、当前棒 brief 与上一棒摘要检索知识。"}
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
            保存为知识草稿
          </button>
          {canManage ? (
            <label className="flex items-center gap-2 text-ink-muted">
              <input
                type="checkbox"
                checked={detail.issue.knowledge_disabled}
                disabled={toggleBusy}
                onChange={toggleKnowledge}
              />
              关闭知识注入
            </label>
          ) : null}
        </div>
      </div>

      {citations.isPending && runID ? (
        <p className="mt-4 text-sm text-ink-muted">
          正在读取知识检索与引用证据…
        </p>
      ) : citations.isError ? (
        <p className="mt-4 text-sm text-ink-muted">
          引用证据暂时读取失败。
          <button
            type="button"
            className="ml-2 underline"
            onClick={() => void citations.refetch()}
          >
            重试
          </button>
        </p>
      ) : null}

      {reviewItems.length && runID ? (
        <div className="mt-4 space-y-3">
          {reviewItems.map((item) => (
            <CitationReviewCard
              key={item.entry_id}
              slug={slug}
              runID={runID}
              citation={item}
              structuredCitations={citations.data?.structured_citations ?? []}
              candidate={retrieval?.candidates.find(
                (candidate) => candidate.entry_id === item.entry_id,
              )}
              canReview={canReview}
              onReviewed={reviewed}
            />
          ))}
        </div>
      ) : null}

      {items.length > 0 ? (
        <details className="mt-3 text-sm">
          <summary className="cursor-pointer text-ink-muted">
            查看带入与引用明细
          </summary>
          <ul className="mt-2 space-y-1">
            {items.map((item) => (
              <li key={item.entry_id} className="flex flex-wrap gap-2">
                <span className="font-mono text-[10px] uppercase tracking-wider text-potato">
                  [{item.label}]
                </span>
                <span>{item.title}</span>
                <span className="text-xs text-ink-muted">
                  {item.review_state === "aligned"
                    ? "人工核验为正式引用"
                    : item.review_state === "context_only"
                      ? "人工确认为仅带入"
                      : item.cited
                        ? "模型已引用"
                        : item.needs_review
                          ? "摘要提及，登记待核验"
                          : "已带入未引用"}
                </span>
              </li>
            ))}
          </ul>
        </details>
      ) : null}

      {retrieval && retrieval.sources.length > 0 ? (
        <details className="mt-3 text-sm">
          <summary className="cursor-pointer text-ink-muted">
            查看这次检索的输入、分数与过滤原因
          </summary>
          <RetrievalTrace retrieval={retrieval} compact />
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
          <p className="text-[12px] leading-relaxed text-ink-muted">
            这里只保存草稿，不会立即进入检索或任务上下文；请在知识库核对来源后发布。
          </p>
          <div className="flex gap-2">
            <button
              type="button"
              className={buttonPrimaryClass}
              disabled={busy || title.trim() === "" || body.trim() === ""}
              onClick={deposit}
            >
              保存草稿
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
