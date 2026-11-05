"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { IssueDetail } from "@/lib/api/types";
import { useRepositories } from "@/lib/hooks/platform";
import {
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
  inputClass,
} from "@/components/ui/form";

function shortSHA(value: string | undefined) {
  if (!value) return "尚未记录";
  return value.slice(0, 12);
}

export function RepositoryPanel({
  slug,
  detail,
  canManage,
  onRefresh,
}: {
  slug: string;
  detail: IssueDetail;
  canManage: boolean;
  onRefresh: () => void;
}) {
  const repositories = useRepositories(slug);
  const queryClient = useQueryClient();
  const [selected, setSelected] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [copied, setCopied] = useState(false);

  const issue = detail.issue;
  const bound = issue.repository_id
    ? repositories.data?.repositories.find(
        (repository) => repository.id === issue.repository_id,
      )
    : undefined;
  const run = detail.latest_run;

  async function changeRepository(repositoryID: string) {
    setBusy(true);
    setError(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/issues/${encodeURIComponent(issue.id)}`,
        { method: "PATCH", body: { repository_id: repositoryID } },
      );
      await queryClient.invalidateQueries({ queryKey: ["repositories", slug] });
      setSelected("");
      onRefresh();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "保存失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  async function copyBranch() {
    if (!issue.repository_branch) return;
    try {
      await navigator.clipboard.writeText(
        `git fetch origin && git checkout ${issue.repository_branch}`,
      );
      setCopied(true);
      window.setTimeout(() => setCopied(false), 2000);
    } catch {
      setError("无法访问剪贴板，请手动复制分支名。");
    }
  }

  if (!issue.repository_id) {
    if (!canManage) return null;
    return (
      <section className="mt-4 rounded-lg border border-dashed border-line px-4 py-3">
        <div className="flex flex-wrap items-center gap-3">
          <p className="text-sm font-medium">这个任务还没有绑定仓库。</p>
          <select
            aria-label="选择仓库"
            className={`${inputClass} mt-0 max-w-xs`}
            value={selected}
            onChange={(event) => setSelected(event.target.value)}
          >
            <option value="">选择仓库…</option>
            {repositories.data?.repositories.map((repository) => (
              <option key={repository.id} value={repository.id}>
                {repository.name} · {repository.execution_mode}
              </option>
            ))}
          </select>
          <button
            type="button"
            className={buttonPrimaryClass}
            disabled={busy || !selected}
            onClick={() => void changeRepository(selected)}
          >
            绑定仓库
          </button>
        </div>
        {error ? <FormError>{error}</FormError> : null}
      </section>
    );
  }

  return (
    <section className="mt-4 rounded-lg border border-line bg-paper-raised px-4 py-3">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-sm">
          <span className="font-mono text-[10px] uppercase tracking-[0.14em] text-potato">
            仓库
          </span>
          <span className="font-medium">
            {bound?.name ?? issue.repository_id}
          </span>
          {bound ? (
            <span className="text-xs text-ink-muted">
              {bound.provider} · {bound.execution_mode}
            </span>
          ) : null}
          <span className="font-mono text-xs text-ink-muted">
            {issue.repository_branch || "等待分支"}
          </span>
          <span className="text-xs text-ink-muted">
            baseline {shortSHA(issue.repository_baseline)}
          </span>
          {run?.repository_head ? (
            <span className="text-xs text-ink-muted">
              head {shortSHA(run.repository_head)}
            </span>
          ) : null}
        </div>
        <div className="flex flex-wrap gap-2">
          <button
            type="button"
            className={buttonSecondaryClass}
            onClick={() => void copyBranch()}
          >
            {copied ? "已复制" : "复制分支命令"}
          </button>
          {canManage ? (
            <button
              type="button"
              className={buttonSecondaryClass}
              disabled={busy}
              onClick={() => void changeRepository("")}
            >
              解绑
            </button>
          ) : null}
        </div>
      </div>
      {canManage ? (
        <div className="mt-3 flex flex-wrap items-center gap-2">
          <select
            aria-label="更换仓库"
            className={`${inputClass} mt-0 max-w-xs`}
            value={selected}
            onChange={(event) => setSelected(event.target.value)}
          >
            <option value="">更换为…</option>
            {repositories.data?.repositories
              .filter((repository) => repository.id !== issue.repository_id)
              .map((repository) => (
                <option key={repository.id} value={repository.id}>
                  {repository.name} · {repository.execution_mode}
                </option>
              ))}
          </select>
          <button
            type="button"
            className={buttonSecondaryClass}
            disabled={busy || !selected}
            onClick={() => void changeRepository(selected)}
          >
            更换
          </button>
          <span className="text-xs text-ink-muted">
            更换后新的运行从新仓库的默认分支开始。
          </span>
        </div>
      ) : null}
      {error ? <FormError>{error}</FormError> : null}
    </section>
  );
}
