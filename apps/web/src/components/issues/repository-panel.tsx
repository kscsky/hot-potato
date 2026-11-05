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

  return (
    <section
      aria-labelledby="repo-title"
      className="overflow-hidden rounded-[18px] bg-paper-raised"
    >
      <div className="flex items-center justify-between gap-3 px-[18px] pb-2.5 pt-[17px]">
        <h2 id="repo-title" className="text-base font-semibold">
          仓库
        </h2>
        <span className="text-[13px] text-ink-muted">
          {bound?.execution_mode ?? (issue.repository_id ? "已绑定" : "未绑定")}
        </span>
      </div>
      <div className="px-[18px] pb-[18px]">
        {!issue.repository_id ? (
          <>
            <p className="text-sm leading-relaxed text-ink-muted">
              {canManage
                ? "这个任务还没有绑定仓库。绑定后，智能体运行会从默认分支开始。"
                : "这个任务还没有绑定仓库。"}
            </p>
            {canManage ? (
              <div className="mt-3">
                <select
                  aria-label="选择仓库"
                  className={`${inputClass} mt-0`}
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
                  className={`${buttonPrimaryClass} mt-2 w-full`}
                  disabled={busy || !selected}
                  onClick={() => void changeRepository(selected)}
                >
                  {busy ? "正在绑定…" : "绑定仓库"}
                </button>
              </div>
            ) : null}
          </>
        ) : (
          <>
            <div className="flex items-center gap-1.5 text-sm font-semibold">
              <span className="h-[7px] w-[7px] rounded-full bg-[#55ad88]" />
              {bound?.name ?? issue.repository_id}
            </div>
            {bound ? (
              <p className="mt-1 text-[12px] text-ink-muted">
                {bound.provider} · 默认分支 {bound.default_branch}
              </p>
            ) : null}
            <div className="mt-2.5 flex items-center gap-2 rounded-[8px] bg-paper-deep px-2.5 py-2">
              <span className="min-w-0 flex-1 truncate text-[12px] text-ink">
                {issue.repository_branch || "等待分支"}
              </span>
              <button
                type="button"
                aria-label="复制分支命令"
                onClick={() => void copyBranch()}
                className="shrink-0 rounded-[6px] bg-paper-raised px-2 py-1 text-[12px] text-ink-muted hover:text-ink"
              >
                {copied ? "已复制" : "复制"}
              </button>
            </div>
            <dl className="mt-3 grid grid-cols-[64px_minmax(0,1fr)] gap-x-3 gap-y-2 text-[13px]">
              <dt className="text-ink-muted">{"baseline "}</dt>
              <dd className="truncate">
                {shortSHA(issue.repository_baseline)}
              </dd>
              <dt className="text-ink-muted">head</dt>
              <dd className="truncate">{shortSHA(run?.repository_head)}</dd>
            </dl>

            {canManage ? (
              <details className="mt-3 border-t border-line pt-3">
                <summary className="cursor-pointer text-[13px] font-medium text-ink-muted hover:text-ink">
                  仓库设置
                </summary>
                <div className="mt-2 space-y-2">
                  <select
                    aria-label="更换仓库"
                    className={`${inputClass} mt-0`}
                    value={selected}
                    onChange={(event) => setSelected(event.target.value)}
                  >
                    <option value="">更换为…</option>
                    {repositories.data?.repositories
                      .filter(
                        (repository) => repository.id !== issue.repository_id,
                      )
                      .map((repository) => (
                        <option key={repository.id} value={repository.id}>
                          {repository.name} · {repository.execution_mode}
                        </option>
                      ))}
                  </select>
                  <div className="flex gap-2">
                    <button
                      type="button"
                      className={buttonSecondaryClass}
                      disabled={busy || !selected}
                      onClick={() => void changeRepository(selected)}
                    >
                      更换
                    </button>
                    <button
                      type="button"
                      className="inline-flex min-h-[42px] items-center justify-center rounded-[10px] px-3 py-2.5 text-sm font-semibold text-danger hover:bg-danger-soft"
                      disabled={busy}
                      onClick={() => void changeRepository("")}
                    >
                      解绑
                    </button>
                  </div>
                </div>
              </details>
            ) : null}
          </>
        )}
        {error ? <FormError>{error}</FormError> : null}
      </div>
    </section>
  );
}
