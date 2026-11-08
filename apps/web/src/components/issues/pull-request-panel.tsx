"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { IssueDetail, PullRequest } from "@/lib/api/types";
import { usePullRequests } from "@/lib/hooks/platform-v2";
import { formatDateTime } from "@/lib/issues";
import { buttonSecondaryClass } from "@/components/ui/form";
import { Pill } from "@/components/ui/platform";

const stateTone: Record<string, "ok" | "warn" | "danger" | "muted" | "info"> = {
  open: "ok",
  merged: "info",
  closed: "muted",
};

const checksTone: Record<string, "ok" | "warn" | "danger" | "muted"> = {
  success: "ok",
  pending: "warn",
  failure: "danger",
  unknown: "muted",
};

export function PullRequestPanel({
  slug,
  detail,
  onRefresh,
}: {
  slug: string;
  detail: IssueDetail;
  onRefresh: () => void;
}) {
  const queryClient = useQueryClient();
  const pullRequests = usePullRequests(slug, detail.issue.id);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  if (!detail.issue.repository_id) return null;

  const items = pullRequests.data?.pull_requests ?? [];
  const repository = detail.issue.repository_id;
  const repositoryLabel = repository ? repository.slice(0, 8) : "仓库";

  async function create() {
    setPending(true);
    setError(null);
    setNotice(null);
    try {
      const pr = await apiFetch<PullRequest>(
        `/api/workspaces/${encodeURIComponent(slug)}/issues/${encodeURIComponent(detail.issue.id)}/pull-requests`,
        { method: "POST" },
      );
      setNotice(`已创建 PR #${pr.number}。`);
      await queryClient.invalidateQueries({
        queryKey: ["pull-requests", slug, detail.issue.id],
      });
      onRefresh();
    } catch (err) {
      if (err instanceof ApiError && err.code === "run_not_finished") {
        setError("需要一次成功且已推送分支的运行，才能创建 Pull Request。");
      } else {
        setError(
          err instanceof ApiError ? err.message : "创建 PR 失败，请重试。",
        );
      }
    } finally {
      setPending(false);
    }
  }

  return (
    <section className="mt-4 rounded-[18px] bg-paper-raised p-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-base font-semibold">Pull Request</h2>
          <p className="mt-0.5 text-[12px] text-ink-muted">
            仓库 {repositoryLabel} · 检查结果随 webhook 同步
          </p>
        </div>
        <button
          type="button"
          onClick={
            items.length > 0 ? () => void pullRequests.refetch() : create
          }
          disabled={pending || pullRequests.isFetching}
          className={buttonSecondaryClass}
        >
          {pending
            ? "创建中…"
            : items.length > 0
              ? "刷新状态"
              : "创建 Pull Request"}
        </button>
      </div>
      {notice ? (
        <div className="mt-3 rounded-[10px] bg-success-soft px-3 py-2 text-[12px] text-leaf">
          {notice}
        </div>
      ) : null}
      {error ? (
        <div className="mt-3 rounded-[10px] bg-danger-soft px-3 py-2 text-[12px] text-danger">
          {error}
        </div>
      ) : null}
      {pullRequests.isPending ? (
        <p className="mt-3 text-[13px] text-ink-muted">正在读取 PR…</p>
      ) : items.length === 0 ? (
        <p className="mt-3 text-[13px] leading-relaxed text-ink-muted">
          还没有 PR。至少需要一次成功的运行，并且分支已经 push 到远端。
        </p>
      ) : (
        <ul className="mt-3 divide-y divide-line">
          {items.map((pr) => (
            <li key={pr.id} className="flex flex-wrap items-center gap-3 py-3">
              <span className="min-w-0 flex-1">
                <a
                  href={pr.url}
                  target="_blank"
                  rel="noreferrer"
                  className="block truncate text-[14px] font-semibold hover:text-ember-strong"
                >
                  #{pr.number} {pr.title}
                </a>
                <span className="mt-0.5 block text-[12px] text-ink-muted">
                  {pr.head_branch} → {pr.base_branch} · 更新于{" "}
                  {formatDateTime(pr.updated_at)}
                </span>
              </span>
              <Pill tone={stateTone[pr.state] ?? "muted"}>{pr.state}</Pill>
              <Pill tone={checksTone[pr.checks_state] ?? "muted"}>
                checks: {pr.checks_state}
              </Pill>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
