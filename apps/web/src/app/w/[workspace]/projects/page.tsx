"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { Project } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { useProjects } from "@/lib/hooks/platform-v2";
import { usePlaybooks, useRepositories } from "@/lib/hooks/platform";
import {
  buttonGhostClass,
  buttonPrimaryClass,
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
  PermissionNotice,
  Pill,
} from "@/components/ui/platform";

type ProjectDraft = {
  name: string;
  description: string;
  playbookId: string;
  repositoryIds: string[];
  defaultRepositoryId: string;
};

const emptyDraft: ProjectDraft = {
  name: "",
  description: "",
  playbookId: "",
  repositoryIds: [],
  defaultRepositoryId: "",
};

export default function ProjectsPage() {
  const params = useParams<{ workspace: string }>();
  const slug = params.workspace;
  const me = useMe();
  const projects = useProjects(slug, "");
  const playbooks = usePlaybooks(slug);
  const repositories = useRepositories(slug);
  const queryClient = useQueryClient();
  const membership = me.data?.memberships.find(
    (item) => item.workspace_slug === slug,
  );
  const canManage =
    membership?.role === "owner" || membership?.role === "admin";

  const [filter, setFilter] = useState<"active" | "archived">("active");
  const [editorOpen, setEditorOpen] = useState(false);
  const [editing, setEditing] = useState<Project | null>(null);
  const [draft, setDraft] = useState<ProjectDraft>(emptyDraft);
  const [repositoriesDirty, setRepositoriesDirty] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const projectList = (projects.data?.projects ?? []).filter((project) =>
    filter === "active"
      ? project.status === "active"
      : project.status === "archived",
  );
  const repositoryName = new Map(
    (repositories.data?.repositories ?? []).map((repository) => [
      repository.id,
      repository.name,
    ]),
  );

  function openCreate() {
    setEditing(null);
    setDraft(emptyDraft);
    setRepositoriesDirty(false);
    setError(null);
    setEditorOpen(true);
  }

  function openEdit(project: Project) {
    setEditing(project);
    setRepositoriesDirty(false);
    setDraft({
      name: project.name,
      description: project.description,
      playbookId: project.default_playbook_id ?? "",
      repositoryIds: project.default_repository_id
        ? [project.default_repository_id]
        : [],
      defaultRepositoryId: project.default_repository_id ?? "",
    });
    setError(null);
    setEditorOpen(true);
  }

  async function saveProject() {
    setBusy(true);
    setError(null);
    try {
      const base = `/api/workspaces/${encodeURIComponent(slug)}/projects`;
      const saved = await apiFetch<Project>(
        editing ? `${base}/${encodeURIComponent(editing.id)}` : base,
        {
          method: editing ? "PATCH" : "POST",
          body: {
            name: draft.name,
            description: draft.description,
            default_playbook_id: draft.playbookId,
          },
        },
      );
      if (draft.repositoryIds.length > 0 || repositoriesDirty || !editing) {
        await apiFetch(`${base}/${encodeURIComponent(saved.id)}/repositories`, {
          method: "PUT",
          body: {
            repository_ids: draft.repositoryIds,
            default_repository_id: draft.defaultRepositoryId,
          },
        });
      }
      await queryClient.invalidateQueries({ queryKey: ["projects", slug] });
      await queryClient.invalidateQueries({
        queryKey: ["project", slug, saved.id],
      });
      setEditorOpen(false);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "保存失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  async function archive(project: Project, restore = false) {
    const verb = restore ? "恢复" : "归档";
    if (!window.confirm(`${verb}项目「${project.name}」？`)) return;
    setBusy(true);
    setError(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/projects/${encodeURIComponent(project.id)}/${restore ? "restore" : "archive"}`,
        { method: "POST" },
      );
      await queryClient.invalidateQueries({ queryKey: ["projects", slug] });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : `${verb}失败，请重试。`);
    } finally {
      setBusy(false);
    }
  }

  if (projects.isPending) {
    return (
      <div>
        <PageHeader title="项目。" subtitle="加载完成前不显示半截列表。" />
        <LoadingBlock rows={3} label="正在加载，不会闪烁或显示半截内容。" />
      </div>
    );
  }

  return (
    <div className="hp-rise">
      <PageHeader
        title="项目。"
        subtitle="把任务、默认仓库和路线模板收进一个长期上下文，成员随时知道现在在推进什么。"
        actions={
          canManage ? (
            <button
              type="button"
              className={buttonPrimaryClass}
              onClick={openCreate}
            >
              新建项目
            </button>
          ) : null
        }
      />

      {!canManage ? (
        <PermissionNotice>
          观察者可以查看项目和任务；创建、编辑、归档需要所有者或管理员。
        </PermissionNotice>
      ) : null}
      {error && !editorOpen ? <FormError>{error}</FormError> : null}

      {editorOpen ? (
        <Card className="mt-5 max-w-[820px]">
          <CardHead title={editing ? "编辑项目" : "新建项目"} meta="PROJECT" />
          {error ? <FormError>{error}</FormError> : null}
          <div className="mt-4 grid gap-4 sm:grid-cols-2">
            <label className="block text-[13px] font-semibold">
              名称
              <input
                value={draft.name}
                onChange={(event) =>
                  setDraft({ ...draft, name: event.target.value })
                }
                className={inputClass}
              />
            </label>
            <label className="block text-[13px] font-semibold">
              默认路线模板
              <select
                value={draft.playbookId}
                onChange={(event) =>
                  setDraft({ ...draft, playbookId: event.target.value })
                }
                className={inputClass}
              >
                <option value="">不指定</option>
                {(playbooks.data?.playbooks ?? []).map((playbook) => (
                  <option key={playbook.id} value={playbook.id}>
                    {playbook.name}
                  </option>
                ))}
              </select>
            </label>
            <label className="block text-[13px] font-semibold sm:col-span-2">
              说明
              <textarea
                value={draft.description}
                onChange={(event) =>
                  setDraft({ ...draft, description: event.target.value })
                }
                rows={2}
                className={inputClass}
              />
            </label>
            <div className="sm:col-span-2">
              <p className="text-[13px] font-semibold">关联仓库</p>
              <div className="mt-2 grid gap-2 sm:grid-cols-2">
                {(repositories.data?.repositories ?? []).map((repository) => {
                  const selected = draft.repositoryIds.includes(repository.id);
                  return (
                    <label
                      key={repository.id}
                      className={`flex cursor-pointer items-center gap-2 rounded-[10px] border px-3 py-2.5 text-[13px] ${
                        selected
                          ? "border-ember bg-teal-soft"
                          : "border-line bg-paper"
                      }`}
                    >
                      <input
                        type="checkbox"
                        checked={selected}
                        onChange={() => {
                          const repositoryIds = selected
                            ? draft.repositoryIds.filter(
                                (id) => id !== repository.id,
                              )
                            : [...draft.repositoryIds, repository.id];
                          setRepositoriesDirty(true);
                          setDraft({
                            ...draft,
                            repositoryIds,
                            defaultRepositoryId: repositoryIds.includes(
                              draft.defaultRepositoryId,
                            )
                              ? draft.defaultRepositoryId
                              : (repositoryIds[0] ?? ""),
                          });
                        }}
                      />
                      <span className="min-w-0 flex-1">
                        <strong className="block truncate">
                          {repository.name}
                        </strong>
                        <span className="text-[11px] text-ink-muted">
                          {repository.execution_mode === "worktree"
                            ? "worktree"
                            : "直接模式"}
                        </span>
                      </span>
                      {draft.defaultRepositoryId === repository.id ? (
                        <Pill tone="info">默认</Pill>
                      ) : selected ? (
                        <button
                          type="button"
                          onClick={() => {
                            setRepositoriesDirty(true);
                            setDraft({
                              ...draft,
                              defaultRepositoryId: repository.id,
                            });
                          }}
                          className="text-[11px] font-semibold text-ember-strong"
                        >
                          设为默认
                        </button>
                      ) : null}
                    </label>
                  );
                })}
                {(repositories.data?.repositories ?? []).length === 0 ? (
                  <p className="text-[12px] text-ink-muted">
                    还没有仓库，可以先去仓库页登记。
                  </p>
                ) : null}
              </div>
            </div>
          </div>
          <div className="mt-4 flex gap-2.5">
            <button
              type="button"
              onClick={saveProject}
              disabled={busy || !draft.name.trim()}
              className={buttonPrimaryClass}
            >
              {busy ? "保存中…" : editing ? "保存修改" : "创建项目"}
            </button>
            <button
              type="button"
              onClick={() => setEditorOpen(false)}
              className={buttonGhostClass}
            >
              取消
            </button>
          </div>
        </Card>
      ) : null}

      <div className="mt-5 flex gap-1.5 rounded-full bg-paper-raised p-1.5 self-start w-fit">
        {(["active", "archived"] as const).map((value) => (
          <button
            key={value}
            type="button"
            onClick={() => setFilter(value)}
            className={`rounded-full px-3 py-1.5 text-[12px] font-semibold ${
              filter === value
                ? "bg-ember text-white"
                : "text-ink-muted hover:text-ink"
            }`}
          >
            {value === "active" ? "进行中" : "已归档"}
          </button>
        ))}
      </div>

      <div className="mt-4">
        {projects.isError ? (
          <ErrorState
            error={projects.error}
            onRetry={() => projects.refetch()}
          />
        ) : projectList.length === 0 ? (
          <EmptyState
            icon="▤"
            title={
              filter === "active" ? "还没有进行中的项目。" : "没有归档项目。"
            }
            copy={
              filter === "active"
                ? "把长期目标收进项目，任务、仓库和模板就有了统一入口。"
                : "归档的项目会保留任务和历史，不会删除数据。"
            }
            action={
              filter === "active" && canManage ? (
                <button
                  type="button"
                  className={buttonPrimaryClass}
                  onClick={openCreate}
                >
                  新建第一个项目
                </button>
              ) : undefined
            }
          />
        ) : (
          <ul className="grid gap-4 md:grid-cols-2">
            {projectList.map((project) => (
              <li
                key={project.id}
                className="rounded-[18px] bg-paper-raised p-5"
              >
                <div className="flex items-start justify-between gap-3">
                  <div className="min-w-0">
                    <Link
                      href={`/w/${slug}/projects/${project.id}`}
                      className="block truncate text-lg font-semibold hover:text-ember-strong"
                    >
                      {project.name}
                    </Link>
                    <p className="mt-1 line-clamp-2 min-h-[2.5rem] text-[13px] text-ink-muted">
                      {project.description || "还没有项目说明。"}
                    </p>
                  </div>
                  <Pill tone={project.status === "active" ? "ok" : "muted"}>
                    {project.status === "active" ? "进行中" : "已归档"}
                  </Pill>
                </div>
                <dl className="mt-4 grid grid-cols-3 gap-2 border-t border-line pt-3 text-[12px]">
                  <div>
                    <dt className="text-ink-muted">进行中</dt>
                    <dd className="mt-1 font-semibold">
                      {project.issue_counts.active}
                    </dd>
                  </div>
                  <div>
                    <dt className="text-ink-muted">待审核</dt>
                    <dd className="mt-1 font-semibold">
                      {project.issue_counts.review}
                    </dd>
                  </div>
                  <div>
                    <dt className="text-ink-muted">已完成</dt>
                    <dd className="mt-1 font-semibold">
                      {project.issue_counts.done}
                    </dd>
                  </div>
                </dl>
                <p className="mt-3 truncate text-[12px] text-ink-muted">
                  默认仓库：
                  {project.default_repository_id
                    ? (repositoryName.get(project.default_repository_id) ??
                      project.default_repository_name)
                    : "未指定"}
                  {" · "}默认模板：{project.default_playbook_name || "未指定"}
                </p>
                <div className="mt-4 flex flex-wrap gap-3 text-[13px]">
                  <Link
                    href={`/w/${slug}/projects/${project.id}`}
                    className="font-semibold text-ink hover:text-ember-strong"
                  >
                    打开
                  </Link>
                  {canManage ? (
                    <>
                      <button
                        type="button"
                        onClick={() => openEdit(project)}
                        className="font-semibold text-ink-muted hover:text-ink"
                      >
                        编辑
                      </button>
                      <button
                        type="button"
                        onClick={() =>
                          archive(project, project.status === "archived")
                        }
                        disabled={busy}
                        className={
                          project.status === "archived"
                            ? "font-semibold text-ember-strong disabled:opacity-50"
                            : "font-semibold text-danger disabled:opacity-50"
                        }
                      >
                        {project.status === "archived" ? "恢复" : "归档"}
                      </button>
                    </>
                  ) : null}
                </div>
                {editing?.id === project.id ? null : null}
              </li>
            ))}
          </ul>
        )}
      </div>
    </div>
  );
}
