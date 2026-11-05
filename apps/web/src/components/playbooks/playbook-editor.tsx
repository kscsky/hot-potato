"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { Playbook } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { useRepositories, useSquads } from "@/lib/hooks/platform";
import { useAgents, useMembers } from "@/lib/hooks/workspace-data";
import {
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
  inputClass,
} from "@/components/ui/form";
import { roleLabel } from "@/lib/issues";

type StepDraft = {
  title: string;
  brief: string;
  assignee: string;
};

function emptyStep(): StepDraft {
  return { title: "", brief: "", assignee: "" };
}

function draftFromPlaybook(playbook: Playbook): StepDraft[] {
  return playbook.steps.map((step) => ({
    title: step.title,
    brief: step.brief,
    assignee:
      step.assignee_kind === "user"
        ? `user:${step.assignee_id}`
        : step.assignee_kind === "agent"
          ? `agent:${step.assignee_id}`
          : `squad_member:${step.assignee_id}`,
  }));
}

export function PlaybookEditor({
  slug,
  playbook,
}: {
  slug: string;
  playbook: Playbook | null;
}) {
  const router = useRouter();
  const queryClient = useQueryClient();
  const me = useMe();
  const squads = useSquads(slug);
  const repositories = useRepositories(slug);
  const members = useMembers(slug);
  const agents = useAgents(slug);

  const membership = me.data?.memberships.find(
    (item) => item.workspace_slug === slug,
  );
  const readonly = !(
    membership?.role === "owner" || membership?.role === "admin"
  );

  const [name, setName] = useState(playbook?.name ?? "");
  const [description, setDescription] = useState(playbook?.description ?? "");
  const [squadId, setSquadId] = useState(playbook?.squad_id ?? "");
  const [repositoryId, setRepositoryId] = useState(
    playbook?.repository_id ?? "",
  );
  const [knowledgeDisabled, setKnowledgeDisabled] = useState(
    playbook?.knowledge_disabled ?? false,
  );
  const [steps, setSteps] = useState<StepDraft[]>(
    playbook ? draftFromPlaybook(playbook) : [emptyStep()],
  );
  const [dragIndex, setDragIndex] = useState<number | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const selectedSquad = (squads.data?.squads ?? []).find(
    (squad) => squad.id === squadId,
  );

  function updateStep(index: number, patch: Partial<StepDraft>) {
    setSteps((current) =>
      current.map((step, stepIndex) =>
        stepIndex === index ? { ...step, ...patch } : step,
      ),
    );
  }

  function moveStep(index: number, direction: -1 | 1) {
    setSteps((current) => {
      const target = index + direction;
      if (target < 0 || target >= current.length) return current;
      const next = [...current];
      const [step] = next.splice(index, 1);
      next.splice(target, 0, step);
      return next;
    });
  }

  function dropStep(index: number) {
    if (dragIndex === null || dragIndex === index) return;
    setSteps((current) => {
      const next = [...current];
      const [step] = next.splice(dragIndex, 1);
      next.splice(index, 0, step);
      return next;
    });
    setDragIndex(null);
  }

  async function save() {
    setBusy(true);
    setError(null);
    try {
      const payload = {
        name,
        description,
        squad_id: squadId || null,
        repository_id: repositoryId || null,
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
      const path = playbook
        ? `/api/workspaces/${encodeURIComponent(slug)}/playbooks/${encodeURIComponent(playbook.id)}`
        : `/api/workspaces/${encodeURIComponent(slug)}/playbooks`;
      await apiFetch(path, {
        method: playbook ? "PUT" : "POST",
        body: payload,
      });
      await queryClient.invalidateQueries({ queryKey: ["playbooks", slug] });
      router.push(`/w/${slug}/playbooks`);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "保存失败，请重试。");
      setBusy(false);
    }
  }

  const canSave =
    name.trim() !== "" &&
    steps.length > 0 &&
    steps.every((step) => step.title.trim() !== "" && step.assignee !== "");

  return (
    <div className="hp-rise">
      <div className="flex flex-wrap items-end justify-between gap-6">
        <div>
          <div className="flex flex-wrap items-center gap-2 text-[13px] text-ink-muted">
            <Link
              href={`/w/${slug}/playbooks`}
              className="hover:text-ember-strong"
            >
              路线模板
            </Link>
            <span className="text-[#a0afb4]">/</span>
            <span>{playbook ? "编辑" : "新建"}</span>
          </div>
          <h1 className="mt-3 max-w-[1000px] overflow-hidden font-display text-[clamp(32px,3.6vw,44px)] font-medium leading-[1.12] tracking-[-0.04em]">
            <span className="hp-title-reveal">
              {playbook
                ? `${playbook.name} · v${playbook.version}`
                : "新建模板"}
            </span>
          </h1>
          <p className="mt-3 max-w-[680px] text-base leading-[1.65] text-ink-muted">
            保存后版本号 +1；已派发的任务继续使用旧版本，不受影响。
          </p>
        </div>
        <Link href={`/w/${slug}/playbooks`} className={buttonSecondaryClass}>
          返回模板
        </Link>
      </div>

      {readonly && membership ? (
        <div className="mt-5 flex items-start gap-2.5 rounded-[12px] bg-warning-soft px-4 py-3 text-sm leading-relaxed text-[#664c25]">
          <span aria-hidden="true" className="font-semibold">
            !
          </span>
          <span>
            <strong>
              你是「{roleLabel(membership.role)}」，这个模板对你只读。
            </strong>{" "}
            修改和派发需要所有者或管理员。
          </span>
        </div>
      ) : null}

      {error ? <FormError>{error}</FormError> : null}

      <div className="mt-5 grid gap-4 xl:grid-cols-[minmax(0,1fr)_330px]">
        <div>
          <section className="rounded-[18px] bg-paper-raised p-5">
            <div className="flex items-center justify-between gap-3">
              <h2 className="text-base font-semibold">基本信息</h2>
              <span className="text-[13px] text-ink-muted">PLAYBOOK</span>
            </div>
            <div className="mt-4 grid gap-4 sm:grid-cols-2">
              <div>
                <label
                  htmlFor="playbook-name"
                  className="block text-[13px] font-semibold"
                >
                  模板名称
                </label>
                <input
                  id="playbook-name"
                  value={name}
                  onChange={(event) => setName(event.target.value)}
                  maxLength={80}
                  disabled={readonly}
                  className={inputClass}
                />
              </div>
              <div>
                <label
                  htmlFor="playbook-description"
                  className="block text-[13px] font-semibold"
                >
                  说明
                </label>
                <input
                  id="playbook-description"
                  value={description}
                  onChange={(event) => setDescription(event.target.value)}
                  disabled={readonly}
                  className={inputClass}
                />
              </div>
              <div>
                <label
                  htmlFor="playbook-squad"
                  className="block text-[13px] font-semibold"
                >
                  默认小队
                </label>
                <select
                  id="playbook-squad"
                  value={squadId}
                  onChange={(event) => setSquadId(event.target.value)}
                  disabled={readonly}
                  className={inputClass}
                >
                  <option value="">不绑定小队</option>
                  {(squads.data?.squads ?? []).map((squad) => (
                    <option key={squad.id} value={squad.id}>
                      {squad.name}
                    </option>
                  ))}
                </select>
                <p className="mt-1.5 text-[13px] text-ink-muted">
                  绑定后，负责人里可以选「小队成员借出的智能体」。
                </p>
              </div>
              <div>
                <label
                  htmlFor="playbook-repository"
                  className="block text-[13px] font-semibold"
                >
                  默认仓库
                </label>
                <select
                  id="playbook-repository"
                  value={repositoryId}
                  onChange={(event) => setRepositoryId(event.target.value)}
                  disabled={readonly}
                  className={inputClass}
                >
                  <option value="">不绑定仓库</option>
                  {(repositories.data?.repositories ?? []).map((repository) => (
                    <option key={repository.id} value={repository.id}>
                      {repository.name} · {repository.execution_mode}
                    </option>
                  ))}
                </select>
                <p className="mt-1.5 text-[13px] text-ink-muted">
                  智能体步骤在这个仓库的 worktree 里执行，互不污染。
                </p>
              </div>
              <label className="flex min-h-[44px] items-center gap-2.5 text-[15px] sm:col-span-2">
                <input
                  type="checkbox"
                  checked={!knowledgeDisabled}
                  disabled={readonly}
                  onChange={(event) =>
                    setKnowledgeDisabled(!event.target.checked)
                  }
                  className="h-[18px] w-[18px] accent-ember"
                />
                派发时带入团队记忆
              </label>
            </div>
          </section>

          <section className="mt-4 rounded-[18px] bg-paper-raised p-5">
            <div className="flex items-center justify-between gap-3">
              <h2 className="text-base font-semibold">步骤</h2>
              <span className="text-[13px] text-ink-muted">
                {steps.length} 步
              </span>
            </div>
            <p className="mt-1.5 text-[13px] leading-relaxed text-ink-muted">
              按住左侧手柄上下拖动排序，也可以用每步的「上移 /
              下移」。顺序就是接力的棒次。
            </p>

            <div className="mt-4 grid gap-1.5">
              {steps.map((step, index) => (
                <div
                  key={index}
                  draggable={!readonly}
                  onDragStart={() => setDragIndex(index)}
                  onDragOver={(event) => {
                    if (!readonly) event.preventDefault();
                  }}
                  onDrop={() => dropStep(index)}
                  onDragEnd={() => setDragIndex(null)}
                  className={`grid gap-3 rounded-[10px] px-3.5 py-3.5 transition-colors sm:grid-cols-[22px_34px_minmax(0,1fr)] ${
                    dragIndex === index ? "bg-teal-soft" : "hover:bg-paper-deep"
                  }`}
                >
                  <span
                    aria-hidden="true"
                    className="grid h-[34px] w-[22px] cursor-grab place-items-center text-slate-muted"
                  >
                    <svg
                      width="12"
                      height="18"
                      viewBox="0 0 12 18"
                      fill="currentColor"
                    >
                      <circle cx="3" cy="3" r="1.6" />
                      <circle cx="9" cy="3" r="1.6" />
                      <circle cx="3" cy="9" r="1.6" />
                      <circle cx="9" cy="9" r="1.6" />
                      <circle cx="3" cy="15" r="1.6" />
                      <circle cx="9" cy="15" r="1.6" />
                    </svg>
                  </span>
                  <span
                    className={`grid h-[34px] w-[34px] place-items-center rounded-full text-[13px] font-semibold ${
                      dragIndex === index
                        ? "bg-ember text-white"
                        : "bg-slate text-white"
                    }`}
                  >
                    {index + 1}
                  </span>
                  <div className="grid gap-3">
                    <div className="grid gap-3 sm:grid-cols-2">
                      <div>
                        <label className="block text-[13px] font-semibold">
                          步骤标题
                        </label>
                        <input
                          aria-label={`第 ${index + 1} 步标题`}
                          value={step.title}
                          maxLength={120}
                          disabled={readonly}
                          onChange={(event) =>
                            updateStep(index, { title: event.target.value })
                          }
                          className={inputClass}
                        />
                      </div>
                      <div>
                        <label className="block text-[13px] font-semibold">
                          负责人
                        </label>
                        <select
                          aria-label={`第 ${index + 1} 步负责人`}
                          value={step.assignee}
                          disabled={readonly}
                          onChange={(event) =>
                            updateStep(index, {
                              assignee: event.target.value,
                            })
                          }
                          className={inputClass}
                        >
                          <option value="">选择负责人</option>
                          <optgroup label="智能体">
                            {(agents.data?.agents ?? []).map((agent) => (
                              <option
                                key={agent.id}
                                value={`agent:${agent.id}`}
                              >
                                {agent.name}
                              </option>
                            ))}
                          </optgroup>
                          <optgroup label="成员">
                            {(members.data?.members ?? []).map((member) => (
                              <option
                                key={member.user_id}
                                value={`user:${member.user_id}`}
                              >
                                {member.display_name}
                              </option>
                            ))}
                          </optgroup>
                          {selectedSquad ? (
                            <optgroup
                              label={`${selectedSquad.name} 借出的智能体`}
                            >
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
                      </div>
                    </div>
                    <div>
                      <label className="block text-[13px] font-semibold">
                        这一步的说明（可选）
                      </label>
                      <input
                        aria-label={`第 ${index + 1} 步说明`}
                        value={step.brief}
                        maxLength={2000}
                        disabled={readonly}
                        onChange={(event) =>
                          updateStep(index, { brief: event.target.value })
                        }
                        className={inputClass}
                      />
                    </div>
                    {!readonly ? (
                      <div className="flex flex-wrap items-center gap-3 text-[13px]">
                        <button
                          type="button"
                          className="font-semibold text-ink-muted underline decoration-line underline-offset-4 hover:text-ink disabled:opacity-40"
                          disabled={index === 0}
                          onClick={() => moveStep(index, -1)}
                        >
                          上移
                        </button>
                        <button
                          type="button"
                          className="font-semibold text-ink-muted underline decoration-line underline-offset-4 hover:text-ink disabled:opacity-40"
                          disabled={index === steps.length - 1}
                          onClick={() => moveStep(index, 1)}
                        >
                          下移
                        </button>
                        <button
                          type="button"
                          className="font-semibold text-ink-muted underline decoration-line underline-offset-4 hover:text-danger"
                          onClick={() =>
                            setSteps((current) =>
                              current.length === 1
                                ? [emptyStep()]
                                : current.filter(
                                    (_, stepIndex) => stepIndex !== index,
                                  ),
                            )
                          }
                        >
                          移除
                        </button>
                      </div>
                    ) : null}
                  </div>
                </div>
              ))}
            </div>

            {!readonly ? (
              <button
                type="button"
                className={`${buttonSecondaryClass} mt-3`}
                onClick={() => setSteps((current) => [...current, emptyStep()])}
              >
                添加步骤
              </button>
            ) : null}

            {!readonly ? (
              <div className="mt-5 flex flex-wrap items-center gap-2 border-t border-line pt-4">
                <button
                  type="button"
                  className={buttonPrimaryClass}
                  disabled={busy || !canSave}
                  onClick={() => void save()}
                >
                  {busy ? "正在保存…" : "保存模板"}
                </button>
                <Link
                  href={`/w/${slug}/playbooks`}
                  className={buttonSecondaryClass}
                >
                  取消
                </Link>
                {playbook ? (
                  <Link
                    href={`/w/${slug}/playbooks?dispatch=${playbook.id}`}
                    className={`${buttonSecondaryClass} ml-auto`}
                  >
                    派发此模板
                  </Link>
                ) : null}
              </div>
            ) : null}
          </section>
        </div>

        <aside className="flex flex-col gap-3">
          <section className="rounded-[18px] bg-paper-raised p-5">
            <div className="flex items-center justify-between gap-3">
              <h2 className="text-base font-semibold">版本</h2>
              <span className="text-[13px] text-ink-muted">
                v{playbook?.version ?? 1}
              </span>
            </div>
            <div className="mt-3 h-1.5 rounded-full bg-paper-deep" />
            <div className="mt-2">
              <div className="flex items-center justify-between gap-3 border-b border-line py-2.5 text-sm">
                <span className="text-ink-muted">当前版本</span>
                <span>v{playbook?.version ?? 1}</span>
              </div>
              <div className="flex items-center justify-between gap-3 border-b border-line py-2.5 text-sm">
                <span className="text-ink-muted">绑定小队</span>
                <span className="truncate text-right">
                  {selectedSquad?.name ?? "不绑定小队"}
                </span>
              </div>
              <div className="flex items-center justify-between gap-3 border-b border-line py-2.5 text-sm">
                <span className="text-ink-muted">默认仓库</span>
                <span className="truncate text-right">
                  {(repositories.data?.repositories ?? []).find(
                    (repository) => repository.id === repositoryId,
                  )?.name ?? "不绑定仓库"}
                </span>
              </div>
              <div className="flex items-center justify-between gap-3 py-2.5 text-sm">
                <span className="text-ink-muted">团队记忆</span>
                <span>{knowledgeDisabled ? "不带记忆" : "派发时带入"}</span>
              </div>
            </div>
          </section>

          <section className="rounded-[18px] bg-paper-raised p-5">
            <h2 className="text-base font-semibold">版本规则</h2>
            <div className="mt-3 h-1.5 rounded-full bg-paper-deep" />
            <p className="mt-3 text-[13px] leading-relaxed text-ink-muted">
              每次保存都会生成新版本；已经派发的任务保留派发时的那一版，不会跟着模板变化。
            </p>
            <p className="mt-2 text-[13px] leading-relaxed text-ink-muted">
              要调整检查项，先改模板，再用新版本派发；不要直接改已派发任务的回合。
            </p>
          </section>
        </aside>
      </div>
    </div>
  );
}
