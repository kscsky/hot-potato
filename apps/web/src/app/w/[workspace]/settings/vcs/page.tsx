"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { GitHubStart } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { useGitHubStatus } from "@/lib/hooks/platform-v2";
import { useRepositories } from "@/lib/hooks/platform";
import {
  buttonGhostClass,
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
} from "@/components/ui/form";
import {
  Card,
  CardHead,
  ErrorState,
  LoadingBlock,
  PageHeader,
  PermissionNotice,
  Pill,
} from "@/components/ui/platform";

export default function GitHubSettingsPage() {
  const params = useParams<{ workspace: string }>();
  const slug = params.workspace;
  const me = useMe();
  const status = useGitHubStatus(slug);
  const repositories = useRepositories(slug);
  const queryClient = useQueryClient();
  const membership = me.data?.memberships.find(
    (item) => item.workspace_slug === slug,
  );
  const canManage =
    membership?.role === "owner" || membership?.role === "admin";

  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function connect() {
    setBusy(true);
    setError(null);
    try {
      const start = await apiFetch<GitHubStart>(
        `/api/workspaces/${encodeURIComponent(slug)}/vcs/github/start`,
      );
      window.location.assign(start.authorize_url);
    } catch (err) {
      setError(
        err instanceof ApiError ? err.message : "无法开始 GitHub 授权。",
      );
      setBusy(false);
    }
  }

  async function disconnect() {
    if (
      !window.confirm(
        "断开 GitHub？导入的仓库、分支和 PR 记录会保留，但无法继续同步。",
      )
    ) {
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await apiFetch(`/api/workspaces/${encodeURIComponent(slug)}/vcs/github`, {
        method: "DELETE",
      });
      await queryClient.invalidateQueries({ queryKey: ["github", slug] });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "断开失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  if (status.isPending) {
    return (
      <div>
        <PageHeader title="把 GitHub 接进来。" />
        <LoadingBlock rows={2} label="正在读取连接状态…" />
      </div>
    );
  }
  if (status.isError) {
    return (
      <div>
        <PageHeader title="把 GitHub 接进来。" />
        <ErrorState error={status.error} onRetry={() => status.refetch()} />
      </div>
    );
  }

  const data = status.data;
  const imported = repositories.data?.repositories ?? [];

  return (
    <div className="hp-rise">
      <PageHeader
        title={data.connected ? "GitHub 已连接。" : "把 GitHub 接进来。"}
        subtitle="连接后可以导入仓库、在任务里创建 Pull Request，并把检查状态同步回来。"
        backHref={`/w/${slug}/settings`}
        backLabel="工作区设置"
      />

      {!canManage ? (
        <PermissionNotice>
          只有工作区所有者和管理员可以连接或断开
          GitHub。你可以查看已连接的账号和导入的仓库。
        </PermissionNotice>
      ) : null}
      {error ? <FormError>{error}</FormError> : null}

      {!data.connected ? (
        <div className="mt-5 grid gap-4 lg:grid-cols-[minmax(0,1fr)_340px]">
          <Card>
            <CardHead title="授权 GitHub" meta="OAUTH" />
            <p className="mt-2 text-[13px] leading-relaxed text-ink-muted">
              Hot Potato 只会读取仓库元数据、读取 PR，并在你明确点击时创建
              PR。不会在后台推送代码或修改分支。
            </p>
            <ul className="mt-4 space-y-2 text-[13px]">
              <li className="rounded-[10px] bg-paper px-3 py-2.5">
                <strong>仓库读取</strong> · 用于列出可导入仓库和默认分支
              </li>
              <li className="rounded-[10px] bg-paper px-3 py-2.5">
                <strong>Pull Request 读写</strong> · 创建和同步任务 PR
              </li>
              <li className="rounded-[10px] bg-paper px-3 py-2.5">
                <strong>只保存元数据</strong> · token
                加密保存，不写入日志和交接包
              </li>
            </ul>
            <div className="mt-4">
              <button
                type="button"
                onClick={connect}
                disabled={!canManage || busy || !data.configured}
                className={buttonPrimaryClass}
              >
                {busy ? "正在跳转…" : "用 GitHub 继续"}
              </button>
              {!data.configured ? (
                <p className="mt-2 text-[12px] text-danger">
                  服务端还没有配置 GitHub OAuth（HP_GITHUB_CLIENT_ID /
                  SECRET）。
                </p>
              ) : null}
            </div>
          </Card>
          <Card>
            <CardHead title="会发生什么" />
            <ol className="mt-3 space-y-3 text-[13px] text-ink-muted">
              <li>1. 跳到 GitHub 授权页。</li>
              <li>2. 回来后选择要导入的仓库。</li>
              <li>3. daemon 在本地克隆，任务仍只在运行时里执行。</li>
            </ol>
          </Card>
        </div>
      ) : (
        <div className="mt-5 grid gap-4 lg:grid-cols-[minmax(0,1fr)_340px]">
          <Card>
            <CardHead
              title="账号"
              meta="CONNECTED"
              actions={
                <Pill tone={data.status === "connected" ? "ok" : "danger"}>
                  {data.status}
                </Pill>
              }
            />
            <div className="mt-3 flex flex-wrap items-center gap-3">
              <span className="inline-flex h-11 w-11 items-center justify-center rounded-full bg-slate font-semibold text-white">
                {data.account_login.slice(0, 1).toUpperCase()}
              </span>
              <div>
                <p className="font-semibold">@{data.account_login}</p>
                <p className="text-[12px] text-ink-muted">
                  授权范围：{data.scopes.join(", ") || "repo"}
                </p>
              </div>
            </div>
            <div className="mt-4 flex flex-wrap gap-2">
              <Link
                href={`/w/${slug}/repositories/import`}
                className={buttonPrimaryClass}
              >
                继续导入仓库
              </Link>
              <Link
                href={`/w/${slug}/repositories`}
                className={buttonSecondaryClass}
              >
                查看仓库
              </Link>
              {canManage ? (
                <>
                  <button
                    type="button"
                    onClick={connect}
                    disabled={busy || !data.configured}
                    className={buttonGhostClass}
                  >
                    重新授权
                  </button>
                  <button
                    type="button"
                    onClick={disconnect}
                    disabled={busy}
                    className="text-[13px] font-semibold text-danger hover:underline disabled:opacity-50"
                  >
                    断开连接
                  </button>
                </>
              ) : null}
            </div>
          </Card>
          <Card>
            <CardHead
              title="已导入"
              actions={<Pill>{imported.length} 个仓库</Pill>}
            />
            <ul className="mt-2 space-y-1.5 text-[13px]">
              {imported.slice(0, 6).map((repository) => (
                <li key={repository.id}>
                  <Link
                    href={`/w/${slug}/repositories/${repository.id}`}
                    className="flex items-center justify-between gap-2 rounded-[8px] px-2 py-2 hover:bg-paper"
                  >
                    <span className="truncate">{repository.name}</span>
                    <span className="text-[11px] text-ink-muted">
                      {repository.execution_mode === "worktree"
                        ? "worktree"
                        : "直接"}
                    </span>
                  </Link>
                </li>
              ))}
              {imported.length === 0 ? (
                <li className="text-ink-muted">还没有导入仓库。</li>
              ) : null}
            </ul>
            <p className="mt-3 text-[12px] leading-relaxed text-ink-muted">
              token 和安装信息不会出现在交接包、日志或页面响应中。
            </p>
          </Card>
        </div>
      )}
    </div>
  );
}
