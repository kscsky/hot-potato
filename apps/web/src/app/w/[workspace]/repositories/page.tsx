"use client";

import { useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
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
import { NoticeBanner } from "@/components/ui/notice-banner";
import { formatDateTime } from "@/lib/issues";

type RepositoryDraft = {
  name: string;
  kind: "git" | "workdir";
  provider: "local" | "git";
  remote_url: string;
  default_branch: string;
  execution_mode: "direct" | "worktree";
};

const emptyDraft: RepositoryDraft = {
  name: "",
  kind: "git",
  provider: "local",
  remote_url: "",
  default_branch: "main",
  execution_mode: "worktree",
};

const emptyWorkdirDraft: RepositoryDraft = {
  ...emptyDraft,
  kind: "workdir",
  execution_mode: "direct",
};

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

  function openCreate(kind: "git" | "workdir") {
    setEditing(null);
    setDraft(kind === "workdir" ? emptyWorkdirDraft : emptyDraft);
    setError(null);
    setEditorOpen(true);
  }

  function openEdit(repository: Repository) {
    setEditing(repository);
    setDraft({
      name: repository.name,
      kind: repository.kind,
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

  const allRepositories = repositories.data?.repositories ?? [];
  const gitRepositories = allRepositories.filter(
    (repo) => repo.kind !== "workdir",
  );
  const workdirRepositories = allRepositories.filter(
    (repo) => repo.kind === "workdir",
  );

  return (
    <div className="hp-rise">
      <div className="flex flex-wrap items-end justify-between gap-7">
        <div>
          <h1 className="max-w-[900px] overflow-hidden font-display text-[clamp(36px,4vw,52px)] font-medium leading-[1.08] tracking-[-0.045em]">
            <span className="hp-title-reveal">仓库与工作目录。</span>
          </h1>
          <p className="mt-3.5 max-w-[680px] text-base leading-[1.65] text-ink-muted">
            Git 仓库有 worktree 隔离、diff
            和占用排队；工作目录是任意本地文件夹，直接执行。本地路径都必须由
            daemon 显式绑定，系统不会猜目录。
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          {canManage ? (
            <Link
              href={`/w/${slug}/repositories/import`}
              className={buttonSecondaryClass}
            >
              从 GitHub 导入
            </Link>
          ) : null}
          {canManage ? (
            <button
              type="button"
              className={buttonSecondaryClass}
              onClick={() => openCreate("workdir")}
            >
              登记工作目录
            </button>
          ) : null}
          {canManage ? (
            <button
              type="button"
              className={buttonPrimaryClass}
              onClick={() => openCreate("git")}
            >
              登记 Git 仓库
            </button>
          ) : null}
        </div>
      </div>

      {!canManage && membership ? (
        <NoticeBanner>
          <strong>你是观察者，仓库对你只读。</strong>{" "}
          可以查看分支、模式和运行时能力；登记与修改需要所有者或管理员。
        </NoticeBanner>
      ) : null}

      {error && !editorOpen ? <FormError>{error}</FormError> : null}

      {editorOpen ? (
        <section className="mt-6 rounded-[18px] bg-paper-raised p-5">
          <div className="flex items-center justify-between gap-3">
            <h2 className="text-base font-semibold">
              {editing
                ? draft.kind === "workdir"
                  ? "修改工作目录"
                  : "修改仓库"
                : draft.kind === "workdir"
                  ? "登记工作目录"
                  : "登记 Git 仓库"}
            </h2>
            <span className="text-[13px] text-ink-muted">
              {draft.kind === "workdir" ? "WORKDIR" : "REPOSITORY"}
            </span>
          </div>
          <div className="mt-4 grid gap-4 sm:grid-cols-2">
            <label className="block text-[13px] font-semibold">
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
            {draft.kind !== "workdir" ? (
              <>
                <label className="block text-[13px] font-semibold">
                  Provider
                  <select
                    className={inputClass}
                    value={draft.provider}
                    onChange={(event) =>
                      setDraft({
                        ...draft,
                        provider: event.target
                          .value as RepositoryDraft["provider"],
                      })
                    }
                  >
                    <option value="local">local</option>
                    <option value="git">git</option>
                  </select>
                </label>
                <label className="block text-[13px] font-semibold sm:col-span-2">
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
                <label className="block text-[13px] font-semibold">
                  默认分支
                  <input
                    className={inputClass}
                    value={draft.default_branch}
                    onChange={(event) =>
                      setDraft({ ...draft, default_branch: event.target.value })
                    }
                  />
                </label>
                <label className="block text-[13px] font-semibold">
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
              </>
            ) : (
              <p className="text-[13px] leading-relaxed text-ink-muted sm:col-span-2">
                工作目录是任意本地文件夹：登记后，在 daemon
                的本地绑定页选择目录即可，不要求 git。运行直接读写该目录，没有
                worktree 隔离、diff 和占用排队。
              </p>
            )}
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

      <div className="mt-6 grid gap-3">
        {repositories.isPending ? (
          <div className="grid gap-3" aria-busy="true">
            <div className="h-36 animate-pulse rounded-[18px] bg-paper-raised" />
            <div className="h-36 animate-pulse rounded-[18px] bg-paper-raised" />
          </div>
        ) : repositories.isError ? (
          <div className="rounded-[18px] bg-paper-raised p-6">
            <p className="text-ink-muted">仓库列表加载失败。</p>
            <button
              type="button"
              onClick={() => repositories.refetch()}
              className={`${buttonPrimaryClass} mt-3`}
            >
              重新加载
            </button>
          </div>
        ) : repositories.data.repositories.length === 0 ? (
          <div className="flex flex-col items-center rounded-[24px] bg-paper-raised px-6 py-16 text-center">
            <h2 className="font-display text-2xl font-medium tracking-[-0.03em]">
              还没有登记位置。
            </h2>
            <p className="mt-2 max-w-[470px] text-base leading-[1.65] text-ink-muted">
              先登记一个 Git 仓库或工作目录，再在 daemon
              的本地绑定页面把它映射到本机路径。
            </p>
            {canManage ? (
              <div className="mt-6 flex flex-wrap justify-center gap-2">
                <button
                  type="button"
                  className={buttonPrimaryClass}
                  onClick={() => openCreate("git")}
                >
                  登记 Git 仓库
                </button>
                <button
                  type="button"
                  className={buttonSecondaryClass}
                  onClick={() => openCreate("workdir")}
                >
                  登记工作目录
                </button>
              </div>
            ) : null}
          </div>
        ) : (
          <>
            {gitRepositories.length > 0 ? (
              <>
                <div className="mt-2 flex items-baseline justify-between gap-3">
                  <h2 className="text-[15px] font-semibold">
                    Git 仓库{" "}
                    <span className="font-normal text-ink-muted">
                      {gitRepositories.length}
                    </span>
                  </h2>
                  <span className="text-[12px] text-ink-muted">
                    worktree 隔离 · diff · 占用排队
                  </span>
                </div>
                {gitRepositories.map((repository) => (
                  <RepositoryCard
                    key={repository.id}
                    slug={slug}
                    repository={repository}
                    canManage={canManage}
                    busy={busy}
                    onEdit={() => openEdit(repository)}
                    onArchive={() => void archive(repository)}
                  />
                ))}
              </>
            ) : null}
            {workdirRepositories.length > 0 ? (
              <>
                <div className="mt-4 flex items-baseline justify-between gap-3">
                  <h2 className="text-[15px] font-semibold">
                    工作目录{" "}
                    <span className="font-normal text-ink-muted">
                      {workdirRepositories.length}
                    </span>
                  </h2>
                  <span className="text-[12px] text-ink-muted">
                    任意文件夹 · 直接执行 · 无隔离 / diff / 排队
                  </span>
                </div>
                {workdirRepositories.map((repository) => (
                  <WorkdirCard
                    key={repository.id}
                    slug={slug}
                    repository={repository}
                    canManage={canManage}
                    busy={busy}
                    onEdit={() => openEdit(repository)}
                    onArchive={() => void archive(repository)}
                  />
                ))}
              </>
            ) : null}
          </>
        )}
      </div>
    </div>
  );
}

function RepositoryCard({
  slug,
  repository,
  canManage,
  busy,
  onEdit,
  onArchive,
}: {
  slug: string;
  repository: Repository;
  canManage: boolean;
  busy: boolean;
  onEdit: () => void;
  onArchive: () => void;
}) {
  const status = useRepositoryStatus(slug, repository.id);
  const [copied, setCopied] = useState(false);

  const runtimes = status.data?.runtimes ?? [];
  const online = runtimes.filter((runtime) => runtime.online);
  const requiresWorktree = repository.execution_mode === "worktree";
  const capable = online.filter(
    (runtime) => runtime.git && (!requiresWorktree || runtime.worktree),
  );
  const healthy = capable.length > 0;

  let state = { label: "读取中", className: "bg-paper-deep text-ink-muted" };
  let note = "正在读取 daemon 上报的运行时能力…";
  if (status.isError) {
    state = { label: "状态未知", className: "bg-danger-soft text-danger" };
    note = "无法读取运行时能力；daemon 可能没有上报。";
  } else if (status.isSuccess) {
    if (runtimes.length === 0) {
      state = { label: "未映射", className: "bg-danger-soft text-danger" };
      note =
        "还没有 daemon 为这个仓库绑定本地路径。浏览器无法访问本机目录，请在运行 daemon 的机器上打开它的本地绑定页面完成绑定。";
    } else if (online.length === 0) {
      state = {
        label: "无在线运行时",
        className: "bg-danger-soft text-danger",
      };
      note = "已登记的运行时全部离线；机器恢复心跳后才会领取新任务。";
    } else if (!healthy) {
      state = { label: "能力不足", className: "bg-danger-soft text-danger" };
      note = requiresWorktree
        ? "在线运行时没有声明 worktree 能力；升级 daemon 或改派到支持 worktree 的机器。"
        : "在线运行时没有声明 git 能力；升级 daemon 后才能执行仓库任务。";
    } else if (status.data?.busy_issue_id) {
      state = {
        label: "占用中",
        className: "bg-warning-soft text-[#865814]",
      };
      note = `正在执行「${status.data.busy_issue_title || "任务"}」${
        (status.data.queued_runs ?? 0) > 0
          ? `，队列里还有 ${status.data.queued_runs} 个运行`
          : ""
      }。直接模式下同一仓库只能串行。`;
    } else if (repository.execution_mode === "direct") {
      state = {
        label: "直接模式 · 串行",
        className: "bg-warning-soft text-[#865814]",
      };
      note = "直接在仓库目录执行，同一仓库同时只允许一个运行。";
    } else {
      state = { label: "正常", className: "bg-success-soft text-leaf" };
      note = "已有在线运行时声明 git + worktree；每次运行使用独立 worktree。";
    }
  }

  async function copyConfig() {
    try {
      await navigator.clipboard.writeText(repository.id);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1800);
    } catch {
      setCopied(false);
    }
  }

  return (
    <article className="rounded-[18px] bg-paper-raised p-5">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2.5">
            <h2 className="text-base font-semibold">{repository.name}</h2>
            <span
              className={`rounded-full px-2.5 py-1 text-[13px] font-medium ${state.className}`}
            >
              {state.label}
            </span>
          </div>
          <p className="mt-1.5 text-[13px] leading-relaxed text-ink-muted">
            {note}
          </p>
          <p className="mt-1.5 text-[12px] text-ink-muted">
            {repository.provider} · {repository.default_branch} ·{" "}
            {repository.execution_mode}
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          <Link
            href={`/w/${slug}/repositories/${repository.id}`}
            className={buttonSecondaryClass}
          >
            详情
          </Link>
          {canManage ? (
            <>
              <button
                type="button"
                className={buttonSecondaryClass}
                onClick={onEdit}
              >
                修改仓库
              </button>
              <button
                type="button"
                className="inline-flex min-h-[42px] items-center justify-center rounded-[10px] px-4 py-2.5 text-sm font-semibold text-danger hover:bg-danger-soft"
                disabled={busy}
                onClick={onArchive}
              >
                归档
              </button>
            </>
          ) : null}
        </div>
      </div>

      <div className="mt-3 flex flex-wrap gap-1.5 text-[12px]">
        <span className="rounded-full bg-paper-deep px-2.5 py-1 font-medium text-ink-muted">
          {requiresWorktree ? "worktree 模式" : "direct 串行"}
        </span>
        <span className="rounded-full bg-paper-deep px-2.5 py-1 font-medium text-ink-muted">
          分支 {repository.default_branch}
        </span>
        {online.length > 0 ? (
          <>
            <span className="rounded-full bg-success-soft px-2.5 py-1 font-medium text-leaf">
              {online.length} 台在线
            </span>
            <span
              className={
                online.some((runtime) => runtime.worktree)
                  ? "rounded-full bg-success-soft px-2.5 py-1 font-medium text-leaf"
                  : "rounded-full bg-danger-soft px-2.5 py-1 font-medium text-danger"
              }
            >
              worktree{" "}
              {online.some((runtime) => runtime.worktree) ? "已声明" : "未声明"}
            </span>
          </>
        ) : (
          <span className="rounded-full bg-danger-soft px-2.5 py-1 font-medium text-danger">
            等待 daemon 上报
          </span>
        )}
      </div>

      {status.data?.busy_issue_id ? (
        <div className="mt-3 flex flex-wrap items-center gap-2 rounded-[10px] bg-paper px-3 py-2 text-[12px]">
          <span className="font-semibold">占用任务</span>
          <Link
            href={`/w/${slug}/issues/${status.data.busy_issue_id}`}
            className="font-semibold text-ember-strong hover:underline"
          >
            {status.data.busy_issue_title ||
              status.data.busy_issue_id.slice(0, 8)}
          </Link>
          <span className="text-ink-muted">
            自 {formatDateTime(status.data.busy_since)} 起
          </span>
          {(status.data.queued_runs ?? 0) > 0 ? (
            <span className="rounded-full bg-warning-soft px-2 py-0.5 font-semibold text-warning-ink">
              队列 {status.data.queued_runs}
            </span>
          ) : null}
        </div>
      ) : null}

      {runtimes.length > 0 ? (
        <ul className="mt-3 grid gap-1.5">
          {runtimes.map((runtime) => (
            <li
              key={runtime.id}
              className="flex flex-wrap items-center gap-2 text-[12px] text-ink-muted"
            >
              <span
                aria-hidden="true"
                className={`h-[7px] w-[7px] rounded-full ${
                  runtime.online ? "bg-[#55ad88]" : "bg-line"
                }`}
              />
              <span className="font-semibold text-ink">{runtime.name}</span>
              <span>{runtime.online ? "在线" : "离线"}</span>
              <span>git {runtime.git ? "已声明" : "未声明"}</span>
              <span>worktree {runtime.worktree ? "已声明" : "未声明"}</span>
              {runtime.path ? (
                <span className="rounded bg-paper-deep px-1.5 py-0.5 font-mono text-[11px]">
                  {runtime.path}
                </span>
              ) : null}
              {runtime.reported_at ? (
                <span>上报于 {formatDateTime(runtime.reported_at)}</span>
              ) : null}
            </li>
          ))}
        </ul>
      ) : null}

      {status.isError || (status.isSuccess && !healthy) ? (
        <div className="mt-3 flex flex-wrap items-center gap-2">
          <a
            href="http://127.0.0.1:18765"
            target="_blank"
            rel="noreferrer"
            className={buttonSecondaryClass}
          >
            打开本地绑定页面
          </a>
          <span className="text-[12px] text-ink-muted">
            浏览器无法访问本机目录，绑定页面要在运行 daemon 的那台机器上打开。
          </span>
          <button
            type="button"
            className="text-[12px] text-ink-muted underline decoration-dotted underline-offset-2 hover:text-ink"
            onClick={() => void copyConfig()}
          >
            {copied ? "已复制" : "复制仓库 ID"}
          </button>
        </div>
      ) : null}
    </article>
  );
}

function WorkdirCard({
  slug,
  repository,
  canManage,
  busy,
  onEdit,
  onArchive,
}: {
  slug: string;
  repository: Repository;
  canManage: boolean;
  busy: boolean;
  onEdit: () => void;
  onArchive: () => void;
}) {
  const status = useRepositoryStatus(slug, repository.id);
  const runtimes = status.data?.runtimes ?? [];
  const online = runtimes.filter((runtime) => runtime.online);
  const mappedPath = runtimes.find((runtime) => runtime.path)?.path ?? "";

  let state = { label: "读取中", className: "bg-paper-deep text-ink-muted" };
  let note = "正在读取 daemon 上报的绑定状态…";
  if (status.isError) {
    state = { label: "状态未知", className: "bg-danger-soft text-danger" };
    note = "无法读取绑定状态；daemon 可能没有上报。";
  } else if (status.isSuccess) {
    if (runtimes.length === 0) {
      state = { label: "未映射", className: "bg-danger-soft text-danger" };
      note =
        "还没有 daemon 为这个目录绑定本地路径。浏览器无法访问本机目录，请在运行 daemon 的机器上打开它的本地绑定页面完成绑定。";
    } else if (online.length === 0) {
      state = {
        label: "无在线运行时",
        className: "bg-danger-soft text-danger",
      };
      note = "已绑定的运行时全部离线；机器恢复心跳后才会领取新任务。";
    } else {
      state = {
        label: "已映射 · 可执行",
        className: "bg-success-soft text-leaf",
      };
      note = "运行直接在这个目录里读写文件，不做 git 校验、隔离和 diff。";
    }
  }

  return (
    <article className="rounded-[18px] bg-paper-raised p-5">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2.5">
            <h2 className="text-base font-semibold">{repository.name}</h2>
            <span className="rounded-full bg-[#efe9dc] px-2.5 py-1 text-[12px] font-medium text-[#7a5b23]">
              工作目录
            </span>
            <span
              className={`rounded-full px-2.5 py-1 text-[13px] font-medium ${state.className}`}
            >
              {state.label}
            </span>
          </div>
          <p className="mt-1.5 text-[13px] leading-relaxed text-ink-muted">
            {note}
          </p>
          {mappedPath ? (
            <p className="mt-1.5 inline-block rounded-lg bg-paper-deep px-2 py-1 font-mono text-[12px] text-ink">
              {mappedPath}
            </p>
          ) : null}
        </div>
        <div className="flex flex-wrap gap-2">
          {canManage ? (
            <>
              <button
                type="button"
                className={buttonSecondaryClass}
                onClick={onEdit}
              >
                重命名
              </button>
              <button
                type="button"
                className="inline-flex min-h-[42px] items-center justify-center rounded-[10px] px-4 py-2.5 text-sm font-semibold text-danger hover:bg-danger-soft"
                disabled={busy}
                onClick={onArchive}
              >
                移除
              </button>
            </>
          ) : null}
        </div>
      </div>

      {runtimes.length > 0 ? (
        <ul className="mt-3 grid gap-1.5">
          {runtimes.map((runtime) => (
            <li
              key={runtime.id}
              className="flex flex-wrap items-center gap-2 text-[12px] text-ink-muted"
            >
              <span
                aria-hidden="true"
                className={`h-[7px] w-[7px] rounded-full ${
                  runtime.online ? "bg-[#55ad88]" : "bg-line"
                }`}
              />
              <span className="font-semibold text-ink">{runtime.name}</span>
              <span>{runtime.online ? "在线" : "离线"}</span>
              {runtime.path ? (
                <span className="rounded bg-paper-deep px-1.5 py-0.5 font-mono text-[11px]">
                  {runtime.path}
                </span>
              ) : null}
              {runtime.reported_at ? (
                <span>上报于 {formatDateTime(runtime.reported_at)}</span>
              ) : null}
            </li>
          ))}
        </ul>
      ) : null}

      {status.isSuccess && runtimes.length === 0 ? (
        <div className="mt-3 flex flex-wrap items-center gap-2">
          <a
            href="http://127.0.0.1:18765"
            target="_blank"
            rel="noreferrer"
            className={buttonSecondaryClass}
          >
            打开本地绑定页面
          </a>
          <span className="text-[12px] text-ink-muted">
            绑定页面要在运行 daemon 的那台机器上打开，任意目录都可以，不要求
            git。
          </span>
        </div>
      ) : null}
    </article>
  );
}
