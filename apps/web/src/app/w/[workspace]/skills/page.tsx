"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useParams } from "next/navigation";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { Skill } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { useSkills } from "@/lib/hooks/platform";
import {
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
  inputClass,
} from "@/components/ui/form";

export default function SkillsPage() {
  const params = useParams<{ workspace: string }>();
  const slug = params.workspace;
  const me = useMe();
  const skills = useSkills(slug);
  const queryClient = useQueryClient();
  const membership = me.data?.memberships.find(
    (item) => item.workspace_slug === slug,
  );
  const canManage =
    membership?.role === "owner" || membership?.role === "admin";

  const [editorOpen, setEditorOpen] = useState(false);
  const [editing, setEditing] = useState<Skill | null>(null);
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [content, setContent] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [agentFilter, setAgentFilter] = useState("all");

  function openCreate() {
    setEditing(null);
    setName("");
    setDescription("");
    setContent("");
    setError(null);
    setEditorOpen(true);
  }

  function openEdit(skill: Skill) {
    setEditing(skill);
    setName(skill.name);
    setDescription(skill.description);
    setContent(skill.content);
    setError(null);
    setEditorOpen(true);
  }

  async function save() {
    setBusy(true);
    setError(null);
    try {
      const path = editing
        ? `/api/workspaces/${encodeURIComponent(slug)}/skills/${encodeURIComponent(editing.id)}`
        : `/api/workspaces/${encodeURIComponent(slug)}/skills`;
      await apiFetch(path, {
        method: editing ? "PATCH" : "POST",
        body: { name, description, content },
      });
      await queryClient.invalidateQueries({ queryKey: ["skills", slug] });
      setEditorOpen(false);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "保存失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  async function archive(skill: Skill) {
    setBusy(true);
    setError(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/skills/${encodeURIComponent(skill.id)}`,
        { method: "DELETE" },
      );
      await queryClient.invalidateQueries({ queryKey: ["skills", slug] });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "归档失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  const skillList = (skills.data?.skills ?? []).filter(
    (skill) => !skill.archived_at,
  );
  const visibleSkills =
    agentFilter === "all"
      ? skillList
      : skillList.filter((skill) =>
          (skill.agent_names ?? []).includes(agentFilter),
        );
  const agentNames = Array.from(
    new Set(skillList.flatMap((skill) => skill.agent_names ?? [])),
  );

  return (
    <div className="hp-rise">
      <div className="flex flex-wrap items-end justify-between gap-7">
        <div>
          <h1 className="max-w-[900px] overflow-hidden font-display text-[clamp(36px,4vw,52px)] font-medium leading-[1.08] tracking-[-0.045em]">
            <span className="hp-title-reveal">技能。</span>
          </h1>
          <p className="mt-3.5 max-w-[650px] text-base leading-[1.65] text-ink-muted">
            技能是可复用的纯文本/Markdown
            操作规程。挂到智能体后，运行时会和团队记忆一起进入提示词。
          </p>
        </div>
        {canManage ? (
          <button
            type="button"
            className={buttonPrimaryClass}
            onClick={openCreate}
          >
            新建技能
          </button>
        ) : null}
      </div>

      <div className="mt-5 flex flex-wrap gap-1.5" aria-label="按智能体筛选">
        <button
          type="button"
          aria-pressed={agentFilter === "all"}
          onClick={() => setAgentFilter("all")}
          className={`rounded-full px-3.5 py-2 text-[13px] font-semibold transition-colors ${
            agentFilter === "all"
              ? "bg-slate text-white"
              : "bg-paper-raised text-ink-muted hover:bg-teal-soft hover:text-ink"
          }`}
        >
          全部 {skillList.length}
        </button>
        {agentNames.map((name) => (
          <button
            key={name}
            type="button"
            aria-pressed={agentFilter === name}
            onClick={() => setAgentFilter(name)}
            className={`rounded-full px-3.5 py-2 text-[13px] font-semibold transition-colors ${
              agentFilter === name
                ? "bg-slate text-white"
                : "bg-paper-raised text-ink-muted hover:bg-teal-soft hover:text-ink"
            }`}
          >
            {name}{" "}
            {
              skillList.filter((skill) =>
                (skill.agent_names ?? []).includes(name),
              ).length
            }
          </button>
        ))}
      </div>

      {error && !editorOpen ? <FormError>{error}</FormError> : null}

      {editorOpen ? (
        <section className="mt-6 rounded-[24px] bg-paper-raised p-6">
          <h2 className="font-display text-xl font-semibold">
            {editing ? "编辑技能" : "新建技能"}
          </h2>
          <div className="mt-4 grid gap-3 sm:grid-cols-2">
            <div>
              <label htmlFor="skill-name" className="block text-sm font-medium">
                名称
              </label>
              <input
                id="skill-name"
                value={name}
                onChange={(event) => setName(event.target.value)}
                maxLength={120}
                className={inputClass}
              />
            </div>
            <div>
              <label
                htmlFor="skill-description"
                className="block text-sm font-medium"
              >
                说明
              </label>
              <input
                id="skill-description"
                value={description}
                onChange={(event) => setDescription(event.target.value)}
                className={inputClass}
              />
            </div>
          </div>
          <div className="mt-3">
            <label
              htmlFor="skill-content"
              className="block text-sm font-medium"
            >
              内容
            </label>
            <textarea
              id="skill-content"
              value={content}
              onChange={(event) => setContent(event.target.value)}
              maxLength={20000}
              rows={10}
              className={inputClass}
              placeholder="写下可复用的检查清单、命令约束或操作步骤。"
            />
          </div>
          {error ? <FormError>{error}</FormError> : null}
          <div className="mt-4 flex gap-2">
            <button
              type="button"
              className={buttonPrimaryClass}
              disabled={busy || name.trim() === "" || content.trim() === ""}
              onClick={save}
            >
              保存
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

      <section className="mt-7">
        {skills.isPending ? (
          <div className="grid gap-4 md:grid-cols-2" aria-busy="true">
            <div className="h-40 animate-pulse rounded-lg bg-line/40" />
            <div className="h-40 animate-pulse rounded-lg bg-line/40" />
          </div>
        ) : skills.isError ? (
          <div className="rounded-lg border border-line bg-paper-raised p-6">
            <p className="text-ink-muted">技能加载失败。</p>
            <button
              type="button"
              onClick={() => skills.refetch()}
              className="mt-3 rounded-md border border-line bg-paper px-3 py-2 text-sm font-medium hover:border-potato"
            >
              重试
            </button>
          </div>
        ) : skillList.length === 0 ? (
          <div className="rounded-lg border border-dashed border-line p-8 text-center">
            <h2 className="font-display text-xl font-semibold">还没有技能。</h2>
            <p className="mx-auto mt-2 max-w-md text-sm leading-relaxed text-ink-muted">
              把固定的操作规范沉淀成技能，再挂到负责相关回合的智能体上。
            </p>
          </div>
        ) : visibleSkills.length === 0 ? (
          <div className="rounded-[18px] bg-paper-raised p-8 text-center text-[13px] text-ink-muted">
            这个智能体还没有绑定技能。切换到「全部」查看其他技能。
          </div>
        ) : (
          <ul className="grid gap-3 lg:grid-cols-2">
            {visibleSkills.map((skill) => (
              <li
                key={skill.id}
                className={`rounded-[18px] p-5 ${
                  skill.archived_at
                    ? "bg-paper-deep opacity-75"
                    : "bg-paper-raised"
                }`}
              >
                <div className="flex flex-wrap items-start justify-between gap-2">
                  <div>
                    <h2 className="text-[16px] font-semibold tracking-[-0.01em]">
                      {skill.name}
                    </h2>
                    <p className="mt-1 text-[13px] text-ink-muted">
                      {skill.description || "没有写说明。"}
                    </p>
                  </div>
                  {skill.archived_at ? (
                    <span className="rounded-full bg-paper-deep px-2.5 py-1 text-[11px] font-semibold text-ink-muted">
                      已归档
                    </span>
                  ) : null}
                </div>
                <div className="mt-2 flex flex-wrap gap-1.5">
                  {(skill.agent_names ?? []).length === 0 ? (
                    <span className="rounded-full bg-paper-deep px-2.5 py-1 text-[11px] font-medium text-ink-muted">
                      未挂载智能体
                    </span>
                  ) : (
                    (skill.agent_names ?? []).map((name) => (
                      <span
                        key={name}
                        className="rounded-full bg-teal-soft px-2.5 py-1 text-[11px] font-medium text-ember-strong"
                      >
                        {name}
                      </span>
                    ))
                  )}
                </div>
                <pre className="mt-3 max-h-48 overflow-y-auto whitespace-pre-wrap break-words rounded-[10px] bg-paper p-3 font-mono text-[12px] leading-[1.7] text-ink-muted">
                  {skill.content}
                </pre>
                {canManage && !skill.archived_at ? (
                  <div className="mt-3 flex gap-3 text-[12px]">
                    <button
                      type="button"
                      className="font-semibold text-ink-muted hover:text-ink"
                      onClick={() => openEdit(skill)}
                    >
                      编辑
                    </button>
                    <button
                      type="button"
                      className="font-semibold text-danger hover:underline"
                      disabled={busy}
                      onClick={() => archive(skill)}
                    >
                      归档
                    </button>
                  </div>
                ) : null}
              </li>
            ))}
          </ul>
        )}
      </section>
    </div>
  );
}
