"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useParams } from "next/navigation";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { Repository } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { useRepositories, useRepositoryStatus } from "@/lib/hooks/platform";
import {
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
  inputClass,
} from "@/components/ui/form";

type RepositoryDraft = {
  name: string;
  provider: "local" | "git";
  remote_url: string;
  default_branch: string;
  execution_mode: "direct" | "worktree";
};

const emptyDraft: RepositoryDraft = {
  name: "",
  provider: "local",
  remote_url: "",
  default_branch: "main",
  execution_mode: "worktree",
};

function RepositoryCapabilities({
  slug,
  repository,
}: {
  slug: string;
  repository: Repository;
}) {
  const status = useRepositoryStatus(slug, repository.id);
  if (status.isPending) {
    return <p className="mt-3 text-xs text-ink-muted">正在读取运行时能力…</p>;
  }
  if (status.isError) {
    return <p className="mt-3 text-xs text-danger">无法读取运行时能力。</p>;
  }
  if (status.data.runtimes.length === 0) {
    return (
      <p className="mt-3 text-xs text-ink-muted">
        还没有运行时声明能力。daemon 需要配置 `--repo-map` 并声明 git
        能力后才能领取仓库运行。
      </p>
    );
  }
  return (
    <ul className="mt-3 space-y-2 text-xs">
      {status.data.runtimes.map((runtime) => (
        <li
          key={runtime.id}
          className="flex flex-wrap items-center gap-2 text-[12px] text-ink-muted"
        >
          <span
            aria-hidden="true"
            className={`h-[7px] w-[7px] rounded-full ${
              runtime.online ? "bg-[#55ad88]" : "bg-line-strong"
            }`}
          />
          <span className="font-semibold text-ink">{runtime.name}</span>
          <span>{runtime.online ? "在线" : "离线"}</span>
          <span
            className={
              runtime.git
                ? "rounded-full bg-success-soft px-2 py-0.5 font-medium text-leaf"
                : "rounded-full bg-paper-deep px-2 py-0.5"
            }
          >
            git {runtime.git ? "已声明" : "未声明"}
          </span>
          <span
            className={
              runtime.worktree
                ? "rounded-full bg-success-soft px-2 py-0.5 font-medium text-leaf"
                : "rounded-full bg-paper-deep px-2 py-0.5"
            }
          >
            worktree {runtime.worktree ? "已声明" : "未声明"}
          </span>
        </li>
      ))}
    </ul>
  );
}

export default function RepositoriesPage() {
  const params = useParams<{ workspace: string }>();
  const slug = params.workspace;
  const me = useMe();
  const repositories = useRepositories(slug);
  const queryClient = useQueryClient();
  const membership = me.data?.memberships.find(
    (item) => item.workspace_slug === slug,
  );
  const canManage =
    membership?.role === "owner" || membership?.role === "admin";

  const [editorOpen, setEditorOpen] = useState(false);
  const [editing, setEditing] = useState<Repository | null>(null);
  const [draft, setDraft] = useState<RepositoryDraft>(emptyDraft);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  function openCreate() {
    setEditing(null);
    setDraft(emptyDraft);
    setError(null);
    setEditorOpen(true);
  }

  function openEdit(repository: Repository) {
    setEditing(repository);
    setDraft({
      name: repository.name,
      provider: repository.provider,
      remote_url: repository.remote_url,
      default_branch: repository.default_branch,
      execution_mode: repository.execution_mode,
    });
    setError(null);
    setEditorOpen(true);
  }

  async function save() {
    setBusy(true);
    setError(null);
    try {
      const base = `/api/workspaces/${encodeURIComponent(slug)}/repositories`;
      await apiFetch(
        editing ? `${base}/${encodeURIComponent(editing.id)}` : base,
        { method: editing ? "PATCH" : "POST", body: draft },
      );
      await queryClient.invalidateQueries({
        queryKey: ["repositories", slug],
      });
      setEditorOpen(false);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "保存失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  async function archive(repository: Repository) {
    if (
      !window.confirm(
        `归档仓库「${repository.name}」？已经产生的分支和产物会保留。`,
      )
    ) {
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/repositories/${encodeURIComponent(repository.id)}`,
        { method: "DELETE" },
      );
      await queryClient.invalidateQueries({
        queryKey: ["repositories", slug],
      });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "归档失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="hp-rise">
      <div className="flex flex-wrap items-end justify-between gap-7">
        <div>
          <h1 className="max-w-[900px] overflow-hidden font-display text-[clamp(36px,4vw,52px)] font-medium leading-[1.08] tracking-[-0.045em]">
            <span className="hp-title-reveal">仓库。</span>
          </h1>
          <p className="mt-3.5 max-w-[650px] text-base leading-[1.65] text-ink-muted">
            服务端只登记逻辑仓库，不保存宿主机路径。daemon 用 --repo-map
            把仓库 ID 映射到本地目录；worktree 模式每个运行独立目录，直接模式同一仓库串行执行。
          </p>
        </div>
        {canManage ? (
          <button
            type="button"
            className={buttonPrimaryClass}
            onClick={openCreate}
          >
            登记仓库
          </button>
        ) : null}
      </div>

      {error && !editorOpen ? <FormError>{error}</FormError> : null}

      {editorOpen ? (
        <section className="mt-6 rounded-[24px] bg-paper-raised p-6">
          <h2 className="font-display text-xl font-semibold">
            {editing ? "修改仓库" : "登记仓库"}
          </h2>
          <div className="mt-4 grid gap-4 sm:grid-cols-2">
            <label className="block text-sm font-medium">
              名称
              <input
                className={inputClass}
                value={draft.name}
                maxLength={80}
                onChange={(event) =>
                  setDraft({ ...draft, name: event.target.value })
                }
              />
            </label>
            <label className="block text-sm font-medium">
              Provider
              <select
                className={inputClass}
                value={draft.provider}
                onChange={(event) =>
                  setDraft({
                    ...draft,
                    provider: event.target.value as RepositoryDraft["provider"],
                  })
                }
              >
                <option value="local">local</option>
                <option value="git">git</option>
              </select>
            </label>
            <label className="block text-sm font-medium sm:col-span-2">
              远端地址（可选，不含凭据）
              <input
                className={inputClass}
                value={draft.remote_url}
                onChange={(event) =>
                  setDraft({ ...draft, remote_url: event.target.value })
                }
                placeholder="https://example.com/team/repo.git"
              />
            </label>
            <label className="block text-sm font-medium">
              默认分支
              <input
                className={inputClass}
                value={draft.default_branch}
                onChange={(event) =>
                  setDraft({ ...draft, default_branch: event.target.value })
                }
              />
            </label>
            <label className="block text-sm font-medium">
              执行模式
              <select
                className={inputClass}
                value={draft.execution_mode}
                onChange={(event) =>
                  setDraft({
                    ...draft,
                    execution_mode: event.target
                      .value as RepositoryDraft["execution_mode"],
                  })
                }
              >
                <option value="worktree">
                  worktree（并发、每运行独立目录）
                </option>
                <option value="direct">direct（原地执行、串行）</option>
              </select>
            </label>
          </div>
          {error ? <FormError>{error}</FormError> : null}
          <div className="mt-4 flex gap-2">
            <button
              type="button"
              className={buttonPrimaryClass}
              disabled={busy || !draft.name.trim()}
              onClick={() => void save()}
            >
              {busy ? "保存中…" : "保存"}
            </button>
            <button
              type="button"
              className={buttonSecondaryClass}
              onClick={() => setEditorOpen(false)}
            >
              取消
            </button>
          </div>
        </section>
      ) : null}

      <div className="mt-6 space-y-3">
        {repositories.isPending ? (
          <div className="animate-pulse space-y-3">
            <div className="h-24 rounded-lg bg-line/40" />
            <div className="h-24 rounded-lg bg-line/40" />
          </div>
        ) : null}
        {repositories.isError ? (
          <p className="text-ink-muted">仓库列表加载失败。</p>
        ) : null}
        {repositories.data?.repositories.length === 0 ? (
          <p className="rounded-lg border border-dashed border-line px-4 py-8 text-center text-ink-muted">
            还没有登记仓库。
          </p>
        ) : null}
        {repositories.data?.repositories.map((repository) => (
          <article
            key={repository.id}
            className="rounded-[20px] bg-paper-raised p-5"
          >
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div>
                <h2 className="font-display text-lg font-semibold">
                  {repository.name}
                </h2>
                <p className="mt-1 font-mono text-xs text-ink-muted">
                  {repository.provider} · {repository.default_branch} ·{" "}
                  {repository.execution_mode}
                </p>
                {repository.remote_url ? (
                  <p className="mt-1 break-all font-mono text-xs text-ink-muted">
                    {repository.remote_url}
                  </p>
                ) : null}
              </div>
              {canManage ? (
                <div className="flex gap-2">
                  <button
                    type="button"
                    className={buttonSecondaryClass}
                    onClick={() => openEdit(repository)}
                  >
                    编辑
                  </button>
                  <button
                    type="button"
                    className={buttonSecondaryClass}
                    disabled={busy}
                    onClick={() => void archive(repository)}
                  >
                    归档
                  </button>
                </div>
              ) : null}
            </div>
            <RepositoryCapabilities slug={slug} repository={repository} />
          </article>
        ))}
      </div>
    </div>
  );
}
