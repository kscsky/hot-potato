"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useParams, useRouter } from "next/navigation";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { Agent, Member, Playbook } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { usePlaybooks, useRepositories, useSquads } from "@/lib/hooks/platform";
import { useAgents, useMembers } from "@/lib/hooks/workspace-data";
import {
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
  inputClass,
} from "@/components/ui/form";

type StepDraft = {
  title: string;
  brief: string;
  assignee: string;
};

function emptyStep(): StepDraft {
  return { title: "", brief: "", assignee: "" };
}

export default function PlaybooksPage() {
  const params = useParams<{ workspace: string }>();
  const slug = params.workspace;
  const router = useRouter();
  const me = useMe();
  const playbooks = usePlaybooks(slug);
  const squads = useSquads(slug);
  const repositories = useRepositories(slug);
  const members = useMembers(slug);
  const agents = useAgents(slug);
  const queryClient = useQueryClient();

  const membership = me.data?.memberships.find(
    (item) => item.workspace_slug === slug,
  );
  const canManage =
    membership?.role === "owner" || membership?.role === "admin";

  const [editorOpen, setEditorOpen] = useState(false);
  const [editing, setEditing] = useState<Playbook | null>(null);
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [squadID, setSquadID] = useState("");
  const [repositoryID, setRepositoryID] = useState("");
  const [knowledgeDisabled, setKnowledgeDisabled] = useState(false);
  const [steps, setSteps] = useState<StepDraft[]>([emptyStep()]);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const [dispatchTarget, setDispatchTarget] = useState<Playbook | null>(null);
  const [dispatchTitle, setDispatchTitle] = useState("");
  const [dispatchDescription, setDispatchDescription] = useState("");
  const [dispatchSquad, setDispatchSquad] = useState("");

  function openCreate() {
    setEditing(null);
    setName("");
    setDescription("");
    setSquadID("");
    setRepositoryID("");
    setKnowledgeDisabled(false);
    setSteps([emptyStep()]);
    setError(null);
    setEditorOpen(true);
  }

  function openEdit(playbook: Playbook) {
    setEditing(playbook);
    setName(playbook.name);
    setDescription(playbook.description);
    setSquadID(playbook.squad_id ?? "");
    setRepositoryID(playbook.repository_id ?? "");
    setKnowledgeDisabled(playbook.knowledge_disabled);
    setSteps(
      playbook.steps.map((step) => ({
        title: step.title,
        brief: step.brief,
        assignee:
          step.assignee_kind === "user"
            ? `user:${step.assignee_id}`
            : step.assignee_kind === "agent"
              ? `agent:${step.assignee_id}`
              : `squad_member:${step.assignee_id}`,
      })),
    );
    setError(null);
    setEditorOpen(true);
  }

  function updateStep(index: number, patch: Partial<StepDraft>) {
    setSteps((current) =>
      current.map((step, stepIndex) =>
        stepIndex === index ? { ...step, ...patch } : step,
      ),
    );
  }

  async function save() {
    setBusy(true);
    setError(null);
    try {
      const payload = {
        name,
        description,
        squad_id: squadID || null,
        repository_id: repositoryID || null,
        knowledge_disabled: knowledgeDisabled,
        steps: steps.map((step) => {
          const [kind, id] = step.assignee.split(":");
          return {
            title: step.title,
            brief: step.brief,
            assignee_kind: kind,
            assignee_id: id,
          };
        }),
      };
      const path = editing
        ? `/api/workspaces/${encodeURIComponent(slug)}/playbooks/${encodeURIComponent(editing.id)}`
        : `/api/workspaces/${encodeURIComponent(slug)}/playbooks`;
      await apiFetch(path, { method: editing ? "PUT" : "POST", body: payload });
      await queryClient.invalidateQueries({ queryKey: ["playbooks", slug] });
      setEditorOpen(false);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "保存失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  async function remove(playbook: Playbook) {
    setBusy(true);
    setError(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/playbooks/${encodeURIComponent(playbook.id)}`,
        { method: "DELETE" },
      );
      await queryClient.invalidateQueries({ queryKey: ["playbooks", slug] });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "删除失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  async function dispatch() {
    if (!dispatchTarget) return;
    setBusy(true);
    setError(null);
    try {
      const detail = await apiFetch<{ issue: { id: string } }>(
        `/api/workspaces/${encodeURIComponent(slug)}/playbooks/${encodeURIComponent(dispatchTarget.id)}/dispatch`,
        {
          method: "POST",
          body: {
            title: dispatchTitle,
            description: dispatchDescription,
            squad_id: dispatchSquad || null,
          },
        },
      );
      await queryClient.invalidateQueries({ queryKey: ["issues", slug] });
      router.push(`/w/${slug}/issues/${detail.issue.id}`);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "派发失败，请重试。");
      setBusy(false);
    }
  }

  const selectedSquad = (squads.data?.squads ?? []).find(
    (squad) => squad.id === squadID,
  );

  return (
    <div>
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <p className="font-mono text-[11px] uppercase tracking-[0.16em] text-potato">
            工作区
          </p>
          <h1 className="mt-2 font-display text-3xl font-semibold tracking-tight">
            路线模板。
          </h1>
          <p className="mt-2 max-w-2xl leading-relaxed text-ink-muted">
            把常用路线保存成模板。派发时复制成任务的回合，之后改模板不会影响已派发的任务。
          </p>
        </div>
        {canManage ? (
          <button
            type="button"
            className={buttonPrimaryClass}
            onClick={openCreate}
          >
            新建模板
          </button>
        ) : null}
      </div>

      {error && !editorOpen && !dispatchTarget ? (
        <FormError>{error}</FormError>
      ) : null}

      {editorOpen ? (
        <section className="mt-6 rounded-lg border border-line bg-paper-raised p-5">
          <h2 className="font-display text-xl font-semibold">
            {editing ? "编辑模板" : "新建模板"}
          </h2>
          <div className="mt-4 grid gap-3 sm:grid-cols-2">
            <div>
              <label
                htmlFor="playbook-name"
                className="block text-sm font-medium"
              >
                模板名称
              </label>
              <input
                id="playbook-name"
                value={name}
                onChange={(event) => setName(event.target.value)}
                maxLength={80}
                className={inputClass}
              />
            </div>
            <div>
              <label
                htmlFor="playbook-squad"
                className="block text-sm font-medium"
              >
                默认小队
              </label>
              <select
                id="playbook-squad"
                value={squadID}
                onChange={(event) => setSquadID(event.target.value)}
                className={inputClass}
              >
                <option value="">不绑定小队</option>
                {(squads.data?.squads ?? []).map((squad) => (
                  <option key={squad.id} value={squad.id}>
                    {squad.name}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label
                htmlFor="playbook-repository"
                className="block text-sm font-medium"
              >
                默认仓库
              </label>
              <select
                id="playbook-repository"
                value={repositoryID}
                onChange={(event) => setRepositoryID(event.target.value)}
                className={inputClass}
              >
                <option value="">不绑定仓库</option>
                {(repositories.data?.repositories ?? []).map((repository) => (
                  <option key={repository.id} value={repository.id}>
                    {repository.name} · {repository.execution_mode}
                  </option>
                ))}
              </select>
            </div>
          </div>
          <div className="mt-3">
            <label
              htmlFor="playbook-description"
              className="block text-sm font-medium"
            >
              说明
            </label>
            <input
              id="playbook-description"
              value={description}
              onChange={(event) => setDescription(event.target.value)}
              className={inputClass}
            />
          </div>
          <label className="mt-3 flex items-center gap-2 text-sm">
            <input
              type="checkbox"
              checked={knowledgeDisabled}
              onChange={(event) => setKnowledgeDisabled(event.target.checked)}
            />
            派发时带入团队记忆
            <span className="text-xs text-ink-muted">
              （关闭后这个模板派发的任务不注入记忆）
            </span>
          </label>

          <div className="mt-5 space-y-3">
            <p className="font-mono text-[10px] uppercase tracking-wider text-ink-muted">
              步骤
            </p>
            {steps.map((step, index) => (
              <div
                key={index}
                className="grid gap-2 rounded-md border border-line bg-paper p-3 sm:grid-cols-[1fr_1fr_auto]"
              >
                <input
                  aria-label={`第 ${index + 1} 步标题`}
                  placeholder="步骤标题"
                  value={step.title}
                  maxLength={120}
                  onChange={(event) =>
                    updateStep(index, { title: event.target.value })
                  }
                  className={inputClass}
                />
                <select
                  aria-label={`第 ${index + 1} 步负责人`}
                  value={step.assignee}
                  onChange={(event) =>
                    updateStep(index, { assignee: event.target.value })
                  }
                  className={inputClass}
                >
                  <option value="">选择负责人</option>
                  <optgroup label="智能体">
                    {(agents.data?.agents ?? []).map((agent: Agent) => (
                      <option key={agent.id} value={`agent:${agent.id}`}>
                        {agent.name}
                      </option>
                    ))}
                  </optgroup>
                  <optgroup label="成员">
                    {(members.data?.members ?? []).map((member: Member) => (
                      <option
                        key={member.user_id}
                        value={`user:${member.user_id}`}
                      >
                        {member.display_name}
                      </option>
                    ))}
                  </optgroup>
                  {selectedSquad ? (
                    <optgroup label={`${selectedSquad.name} 借出的智能体`}>
                      {selectedSquad.members.map((member) => (
                        <option
                          key={member.user_id}
                          value={`squad_member:${member.user_id}`}
                        >
                          {member.display_name}
                          {member.agent_name
                            ? ` · ${member.agent_name}`
                            : " · 未借出"}
                        </option>
                      ))}
                    </optgroup>
                  ) : null}
                </select>
                <button
                  type="button"
                  className="text-sm text-ink-muted underline decoration-line underline-offset-4 hover:text-danger"
                  onClick={() =>
                    setSteps((current) =>
                      current.length === 1
                        ? [emptyStep()]
                        : current.filter((_, stepIndex) => stepIndex !== index),
                    )
                  }
                >
                  移除
                </button>
                <input
                  aria-label={`第 ${index + 1} 步说明`}
                  placeholder="这一步的说明（可选）"
                  value={step.brief}
                  maxLength={2000}
                  onChange={(event) =>
                    updateStep(index, { brief: event.target.value })
                  }
                  className={`${inputClass} sm:col-span-2`}
                />
              </div>
            ))}
            <button
              type="button"
              className={buttonSecondaryClass}
              onClick={() => setSteps((current) => [...current, emptyStep()])}
            >
              添加步骤
            </button>
          </div>

          {error ? <FormError>{error}</FormError> : null}

          <div className="mt-4 flex gap-2">
            <button
              type="button"
              className={buttonPrimaryClass}
              disabled={
                busy ||
                name.trim() === "" ||
                steps.some(
                  (step) => step.title.trim() === "" || step.assignee === "",
                )
              }
              onClick={save}
            >
              保存模板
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

      {dispatchTarget ? (
        <section className="mt-6 rounded-lg border border-potato bg-paper-raised p-5">
          <h2 className="font-display text-xl font-semibold">
            派发「{dispatchTarget.name}」
          </h2>
          <div className="mt-3 grid gap-3 sm:grid-cols-2">
            <div>
              <label
                htmlFor="dispatch-title"
                className="block text-sm font-medium"
              >
                任务标题
              </label>
              <input
                id="dispatch-title"
                value={dispatchTitle}
                onChange={(event) => setDispatchTitle(event.target.value)}
                className={inputClass}
              />
            </div>
            <div>
              <label
                htmlFor="dispatch-squad"
                className="block text-sm font-medium"
              >
                小队（可选）
              </label>
              <select
                id="dispatch-squad"
                value={dispatchSquad}
                onChange={(event) => setDispatchSquad(event.target.value)}
                className={inputClass}
              >
                <option value="">
                  使用模板默认
                  {dispatchTarget.squad_name
                    ? `：${dispatchTarget.squad_name}`
                    : ""}
                </option>
                {(squads.data?.squads ?? []).map((squad) => (
                  <option key={squad.id} value={squad.id}>
                    {squad.name}
                  </option>
                ))}
              </select>
            </div>
          </div>
          <div className="mt-3">
            <label
              htmlFor="dispatch-description"
              className="block text-sm font-medium"
            >
              任务说明
            </label>
            <input
              id="dispatch-description"
              value={dispatchDescription}
              onChange={(event) => setDispatchDescription(event.target.value)}
              className={inputClass}
            />
          </div>
          {error ? <FormError>{error}</FormError> : null}
          <div className="mt-4 flex gap-2">
            <button
              type="button"
              className={buttonPrimaryClass}
              disabled={busy || dispatchTitle.trim() === ""}
              onClick={dispatch}
            >
              派发任务
            </button>
            <button
              type="button"
              className={buttonSecondaryClass}
              onClick={() => setDispatchTarget(null)}
            >
              取消
            </button>
          </div>
        </section>
      ) : null}

      <section className="mt-7">
        {playbooks.isPending ? (
          <div className="grid gap-4 md:grid-cols-2" aria-busy="true">
            <div className="h-48 animate-pulse rounded-lg bg-line/40" />
            <div className="h-48 animate-pulse rounded-lg bg-line/40" />
          </div>
        ) : playbooks.isError ? (
          <div className="rounded-lg border border-line bg-paper-raised p-6">
            <p className="text-ink-muted">路线模板加载失败。</p>
            <button
              type="button"
              onClick={() => playbooks.refetch()}
              className="mt-3 rounded-md border border-line bg-paper px-3 py-2 text-sm font-medium hover:border-potato"
            >
              重试
            </button>
          </div>
        ) : playbooks.data.playbooks.length === 0 ? (
          <div className="rounded-lg border border-dashed border-line p-8 text-center">
            <h2 className="font-display text-xl font-semibold">
              还没有路线模板。
            </h2>
            <p className="mx-auto mt-2 max-w-md text-sm leading-relaxed text-ink-muted">
              建一个模板，下一步就能直接派发，不用重新配路线。
            </p>
          </div>
        ) : (
          <ul className="grid gap-4 lg:grid-cols-2">
            {playbooks.data.playbooks.map((playbook) => (
              <li
                key={playbook.id}
                className="rounded-lg border border-line bg-paper-raised p-5"
              >
                <div className="flex flex-wrap items-start justify-between gap-2">
                  <div>
                    <h2 className="font-display text-xl font-semibold">
                      {playbook.name}
                    </h2>
                    <p className="mt-1 text-sm text-ink-muted">
                      {playbook.description || "没有写说明。"}
                    </p>
                  </div>
                  <span className="rounded-full border border-line px-2.5 py-1 font-mono text-[10px] uppercase tracking-wider text-ink-muted">
                    v{playbook.version}
                  </span>
                </div>
                <p className="mt-2 font-mono text-[10px] uppercase tracking-wider text-ink-muted">
                  {playbook.squad_name || "不绑定小队"} ·{" "}
                  {playbook.repository_name || "不绑定仓库"} ·{" "}
                  {playbook.knowledge_disabled ? "不带记忆" : "带入团队记忆"}
                </p>
                <ol className="mt-3 space-y-1.5 text-sm">
                  {playbook.steps.map((step) => (
                    <li key={step.id} className="flex items-baseline gap-2">
                      <span className="font-mono text-[10px] text-ink-muted">
                        {step.position}
                      </span>
                      <span>{step.title}</span>
                      <span className="text-ink-muted">
                        · {step.assignee_name}
                      </span>
                    </li>
                  ))}
                </ol>
                <div className="mt-4 flex flex-wrap gap-3 text-sm">
                  <button
                    type="button"
                    className={buttonPrimaryClass}
                    onClick={() => {
                      setDispatchTarget(playbook);
                      setDispatchTitle(playbook.name);
                      setDispatchDescription("");
                      setDispatchSquad("");
                      setError(null);
                    }}
                  >
                    派发
                  </button>
                  {canManage ? (
                    <>
                      <button
                        type="button"
                        className="self-center font-medium text-ink-muted underline decoration-line underline-offset-4 hover:text-ink"
                        onClick={() => openEdit(playbook)}
                      >
                        编辑
                      </button>
                      <button
                        type="button"
                        className="self-center font-medium text-ink-muted underline decoration-line underline-offset-4 hover:text-danger"
                        disabled={busy}
                        onClick={() => remove(playbook)}
                      >
                        删除
                      </button>
                    </>
                  ) : null}
                </div>
              </li>
            ))}
          </ul>
        )}
      </section>
    </div>
  );
}
