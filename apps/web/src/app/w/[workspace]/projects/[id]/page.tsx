"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import { useMe } from "@/lib/auth/use-me";
import {
  useProject,
  useProjectIssues,
  useProjectRepositories,
} from "@/lib/hooks/platform-v2";
import { formatDateTime } from "@/lib/issues";
import {
  buttonGhostClass,
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
  inputClass,
} from "@/components/ui/form";
import {
  Card,
  CardHead,
  EmptyState,
  ErrorState,
  LoadingBlock,
  PageHeader,
  Pill,
  StatCard,
} from "@/components/ui/platform";
import { TurnStateBadge } from "@/components/ui/turn-state-badge";

export default function ProjectDetailPage() {
  const params = useParams<{ workspace: string; id: string }>();
  const slug = params.workspace;
  const projectId = params.id;
  const me = useMe();
  const project = useProject(slug, projectId);
  const issues = useProjectIssues(slug, projectId);
  const repositories = useProjectRepositories(slug, projectId);
  const queryClient = useQueryClient();
  const membership = me.data?.memberships.find(
    (item) => item.workspace_slug === slug,
  );
  const canManage =
    membership?.role === "owner" || membership?.role === "admin";

  const [editing, setEditing] = useState(false);
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  if (project.isPending) {
    return (
      <div>
        <PageHeader title="正在读取项目。" />
        <LoadingBlock rows={3} />
      </div>
    );
  }
  if (project.isError) {
    return (
      <div>
        <PageHeader title="项目暂时没接上。" />
        <ErrorState error={project.error} onRetry={() => project.refetch()} />
      </div>
    );
  }

  const data = project.data;
  const issueList = issues.data?.issues ?? [];
  const repositoryList = repositories.data?.repositories ?? [];

  async function saveInfo() {
    setBusy(true);
    setError(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/projects/${encodeURIComponent(projectId)}`,
        { method: "PATCH", body: { name, description } },
      );
      await queryClient.invalidateQueries({
        queryKey: ["project", slug, projectId],
      });
      await queryClient.invalidateQueries({ queryKey: ["projects", slug] });
      setEditing(false);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "保存失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="hp-rise">
      <Link
        href={`/w/${slug}/projects`}
        className="text-[13px] font-semibold text-ink-muted hover:text-ink"
      >
        ← 项目
      </Link>
      <div className="mt-3.5">
        <PageHeader
          title={`${data.name}。`}
          subtitle={`创建于 ${formatDateTime(data.created_at)} · ${
            data.description || "还没有项目说明。"
          }`}
          actions={
            <>
              <Link
                href={`/w/${slug}/issues/new?project_id=${encodeURIComponent(data.id)}${
                  data.default_repository_id
                    ? `&repository_id=${encodeURIComponent(data.default_repository_id)}`
                    : ""
                }`}
                className={buttonPrimaryClass}
              >
                在项目里建任务
              </Link>
              {canManage ? (
                <button
                  type="button"
                  className={buttonSecondaryClass}
                  onClick={() => {
                    setName(data.name);
                    setDescription(data.description);
                    setEditing((value) => !value);
                    setError(null);
                  }}
                >
                  {editing ? "收起编辑" : "编辑"}
                </button>
              ) : null}
            </>
          }
        />
      </div>

      {data.status === "archived" ? (
        <div className="mt-5 rounded-[12px] bg-warning-soft px-4 py-3 text-sm text-warning-ink">
          项目已归档，不能再新建任务。恢复项目后才能继续。
        </div>
      ) : null}
      {error ? <FormError>{error}</FormError> : null}

      {editing ? (
        <Card className="mt-5 max-w-[760px]">
          <CardHead title="编辑项目" meta="PROJECT" />
          <div className="mt-4 grid gap-4">
            <label className="block text-[13px] font-semibold">
              名称
              <input
                value={name}
                onChange={(event) => setName(event.target.value)}
                className={inputClass}
              />
            </label>
            <label className="block text-[13px] font-semibold">
              描述
              <textarea
                value={description}
                onChange={(event) => setDescription(event.target.value)}
                rows={3}
                className={inputClass}
              />
            </label>
          </div>
          <div className="mt-4 flex gap-2.5">
            <button
              type="button"
              onClick={saveInfo}
              disabled={busy}
              className={buttonPrimaryClass}
            >
              {busy ? "保存中…" : "保存"}
            </button>
            <button
              type="button"
              onClick={() => setEditing(false)}
              className={buttonGhostClass}
            >
              取消
            </button>
          </div>
        </Card>
      ) : null}

      <div className="mt-5 grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <StatCard
          label="进行中"
          value={data.issue_counts.active}
          detail={`${data.issue_counts.review} 个待审核`}
        />
        <StatCard
          label="已完成"
          value={data.issue_counts.done}
          detail="整个项目累计"
        />
        <StatCard
          label="关联仓库"
          value={repositoryList.length || (data.default_repository_id ? 1 : 0)}
          detail={data.default_repository_name || "未指定默认仓库"}
        />
        <StatCard
          label="默认模板"
          value={data.default_playbook_name || "未指定"}
          detail="新建任务时可直接带入"
        />
      </div>

      <div className="mt-6 grid gap-4 lg:grid-cols-[minmax(0,1fr)_300px]">
        <Card>
          <CardHead
            title="项目任务"
            actions={
              <Link
                href={`/w/${slug}/issues?project_id=${encodeURIComponent(data.id)}`}
                className="text-[12px] font-semibold text-ember-strong"
              >
                查看全部
              </Link>
            }
          />
          {issues.isPending ? (
            <LoadingBlock rows={2} />
          ) : issues.isError ? (
            <ErrorState error={issues.error} onRetry={() => issues.refetch()} />
          ) : issueList.length === 0 ? (
            <EmptyState
              icon="＋"
              title="项目里还没有任务。"
              copy="建一个任务，把它和默认仓库、路线模板串起来。"
              action={
                data.status === "active" ? (
                  <Link
                    href={`/w/${slug}/issues/new?project_id=${encodeURIComponent(data.id)}`}
                    className={buttonPrimaryClass}
                  >
                    新建任务
                  </Link>
                ) : undefined
              }
            />
          ) : (
            <ul className="mt-2 space-y-1">
              {issueList.map((issue) => (
                <li key={issue.id}>
                  <Link
                    href={`/w/${slug}/issues/${issue.id}`}
                    className="flex flex-wrap items-center gap-3 rounded-[10px] px-2 py-3 text-sm hover:bg-paper"
                  >
                    <span className="min-w-0 flex-1">
                      <span className="block truncate font-semibold">
                        {issue.title}
                      </span>
                      <span className="mt-0.5 block text-[12px] text-ink-muted">
                        {issue.done_count}/{issue.turn_count} 棒完成 · 更新于{" "}
                        {formatDateTime(issue.updated_at)}
                      </span>
                    </span>
                    {issue.current_turn ? (
                      <TurnStateBadge
                        state={issue.current_turn.state}
                        isCurrentHolder={
                          issue.current_turn.holder_kind === "member" &&
                          issue.current_turn.holder_id === me.data?.user.id
                        }
                      />
                    ) : (
                      <Pill tone={issue.status === "done" ? "ok" : "muted"}>
                        {issue.status === "done" ? "已完成" : issue.status}
                      </Pill>
                    )}
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </Card>

        <aside className="space-y-4">
          <Card>
            <CardHead title="项目资源" />
            <div className="mt-3 space-y-2 text-[13px]">
              <div className="flex items-center justify-between gap-3">
                <span className="text-ink-muted">默认路线</span>
                <strong>{data.default_playbook_name || "未指定"}</strong>
              </div>
              <div className="flex items-center justify-between gap-3">
                <span className="text-ink-muted">默认仓库</span>
                <strong>{data.default_repository_name || "未指定"}</strong>
              </div>
              <div className="flex items-center justify-between gap-3">
                <span className="text-ink-muted">状态</span>
                <Pill tone={data.status === "active" ? "ok" : "muted"}>
                  {data.status === "active" ? "进行中" : "已归档"}
                </Pill>
              </div>
            </div>
            {repositoryList.length > 0 ? (
              <div className="mt-3 flex flex-wrap gap-1.5">
                {repositoryList.map((repository) => (
                  <Pill
                    key={repository.repository_id}
                    tone={repository.is_default ? "info" : "muted"}
                  >
                    {repository.name}
                    {repository.is_default ? " · 默认" : ""}
                  </Pill>
                ))}
              </div>
            ) : null}
          </Card>
          <Card>
            <CardHead title="项目入口" />
            <div className="mt-2">
              <Link
                href={`/w/${slug}/issues/new?project_id=${encodeURIComponent(data.id)}`}
                className="flex items-center justify-between gap-3 border-b border-line py-2.5 text-[13px] hover:text-ember-strong"
              >
                <span className="text-ink-muted">新建项目任务</span>
                <span>→</span>
              </Link>
              <Link
                href={`/w/${slug}/projects`}
                className="flex items-center justify-between gap-3 border-b border-line py-2.5 text-[13px] hover:text-ember-strong"
              >
                <span className="text-ink-muted">返回项目列表</span>
                <span>→</span>
              </Link>
              <Link
                href={`/w/${slug}/repositories`}
                className="flex items-center justify-between gap-3 py-2.5 text-[13px] hover:text-ember-strong"
              >
                <span className="text-ink-muted">管理仓库</span>
                <span>→</span>
              </Link>
            </div>
          </Card>
        </aside>
      </div>
    </div>
  );
}
