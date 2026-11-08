"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { RepositoriesResponse } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import {
  useGitHubRepositories,
  useGitHubStatus,
} from "@/lib/hooks/platform-v2";
import { useRepositories } from "@/lib/hooks/platform";
import {
  buttonGhostClass,
  buttonPrimaryClass,
  FormError,
  inputClass,
} from "@/components/ui/form";
import {
  Card,
  EmptyState,
  ErrorState,
  LoadingBlock,
  PageHeader,
  PermissionNotice,
  Pill,
} from "@/components/ui/platform";

export default function RepositoryImportPage() {
  const params = useParams<{ workspace: string }>();
  const slug = params.workspace;
  const me = useMe();
  const github = useGitHubStatus(slug);
  const repositories = useRepositories(slug);
  const membership = me.data?.memberships.find(
    (item) => item.workspace_slug === slug,
  );
  const canManage =
    membership?.role === "owner" || membership?.role === "admin";

  const [query, setQuery] = useState("");
  const remote = useGitHubRepositories(
    slug,
    query,
    Boolean(github.data?.connected),
  );
  const queryClient = useQueryClient();
  const [selected, setSelected] = useState<string[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [imported, setImported] = useState<string | null>(null);

  const importedURLs = new Set(
    (repositories.data?.repositories ?? []).map(
      (repository) => repository.remote_url,
    ),
  );
  const rows = remote.data?.repositories ?? [];

  function toggle(id: string) {
    setSelected((current) =>
      current.includes(id)
        ? current.filter((value) => value !== id)
        : [...current, id],
    );
  }

  async function importSelected() {
    if (selected.length === 0) return;
    setBusy(true);
    setError(null);
    setImported(null);
    try {
      const result = await apiFetch<RepositoriesResponse>(
        `/api/workspaces/${encodeURIComponent(slug)}/vcs/github/repositories/import`,
        { method: "POST", body: { external_ids: selected } },
      );
      await queryClient.invalidateQueries({ queryKey: ["repositories", slug] });
      await queryClient.invalidateQueries({
        queryKey: ["github-repositories", slug],
      });
      setImported(`${result.repositories.length} 个仓库已导入。`);
      setSelected([]);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "导入失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  if (github.isPending) {
    return (
      <div>
        <PageHeader title="从 GitHub 导入。" />
        <LoadingBlock rows={3} label="正在读取 GitHub 连接…" />
      </div>
    );
  }

  if (!github.data?.connected) {
    return (
      <div className="hp-rise">
        <PageHeader
          title="从 GitHub 导入。"
          subtitle="先连接 GitHub，再把选中的仓库登记为工作区仓库。"
          backHref={`/w/${slug}/repositories`}
          backLabel="仓库"
        />
        <EmptyState
          icon="⌘"
          title="GitHub 还没有连接。"
          copy="连接后可以选择私有或公开仓库；真正的 clone 发生在 daemon 本机。"
          action={
            <Link
              href={`/w/${slug}/settings/vcs`}
              className={buttonPrimaryClass}
            >
              去连接 GitHub
            </Link>
          }
        />
      </div>
    );
  }

  return (
    <div className="hp-rise">
      <PageHeader
        title="从 GitHub 导入。"
        subtitle="导入只登记逻辑仓库；daemon 按本地路径映射 clone，服务端不存代码。"
        backHref={`/w/${slug}/repositories`}
        backLabel="仓库"
        actions={
          <button
            type="button"
            onClick={importSelected}
            disabled={!canManage || busy || selected.length === 0}
            className={buttonPrimaryClass}
          >
            {busy ? "导入中…" : `导入选中的 ${selected.length || ""} 个`}
          </button>
        }
      />

      {!canManage ? (
        <PermissionNotice>
          只有所有者和管理员可以导入仓库。你可以查看已导入的仓库列表。
        </PermissionNotice>
      ) : null}
      {error ? <FormError>{error}</FormError> : null}
      {imported ? (
        <div className="mt-5 rounded-[12px] bg-success-soft px-4 py-3 text-sm text-leaf">
          {imported}
        </div>
      ) : null}

      <Card className="mt-5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <input
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            placeholder="搜索 owner/repo 或仓库名"
            className={`${inputClass} mt-0 max-w-[420px]`}
          />
          <div className="flex items-center gap-2 text-[12px] text-ink-muted">
            <Pill tone="ok">已连接 @{github.data.account_login}</Pill>
            <span>{rows.length} 个可选仓库</span>
          </div>
        </div>

        <div className="mt-4">
          {remote.isPending ? (
            <LoadingBlock rows={3} />
          ) : remote.isError ? (
            <ErrorState error={remote.error} onRetry={() => remote.refetch()} />
          ) : rows.length === 0 ? (
            <EmptyState
              icon="⌕"
              title={query ? "没有匹配的仓库。" : "没有可导入的仓库。"}
              copy={
                query
                  ? "换一个关键词试试。"
                  : "检查 GitHub 授权范围是否包含 repo。"
              }
              action={
                <Link
                  href={`/w/${slug}/settings/vcs`}
                  className={buttonGhostClass}
                >
                  检查 GitHub 连接
                </Link>
              }
            />
          ) : (
            <ul className="space-y-1.5">
              {rows.map((repository) => {
                const already = importedURLs.has(repository.clone_url);
                const checked = selected.includes(repository.external_id);
                return (
                  <li key={repository.external_id}>
                    <label
                      className={`flex cursor-pointer flex-wrap items-center gap-3 rounded-[12px] border px-3 py-3 ${
                        checked
                          ? "border-ember bg-teal-soft"
                          : "border-line bg-paper-raised"
                      } ${already ? "opacity-60" : ""}`}
                    >
                      <input
                        type="checkbox"
                        checked={checked}
                        disabled={already || !canManage}
                        onChange={() => toggle(repository.external_id)}
                      />
                      <span className="min-w-0 flex-1">
                        <span className="block truncate text-[14px] font-semibold">
                          {repository.full_name}
                        </span>
                        <span className="mt-0.5 block text-[12px] text-ink-muted">
                          {repository.default_branch} ·{" "}
                          {repository.private ? "私有仓库" : "公开仓库"}
                        </span>
                      </span>
                      <Pill tone={already ? "muted" : "ok"}>
                        {already ? "已导入" : checked ? "已选择" : "可导入"}
                      </Pill>
                    </label>
                  </li>
                );
              })}
            </ul>
          )}
        </div>
      </Card>
    </div>
  );
}
