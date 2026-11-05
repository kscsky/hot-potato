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

  return (
    <div>
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <p className="font-mono text-[11px] uppercase tracking-[0.16em] text-potato">
            工作区
          </p>
          <h1 className="mt-2 font-display text-3xl font-semibold tracking-tight">
            技能。
          </h1>
          <p className="mt-2 max-w-2xl leading-relaxed text-ink-muted">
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

      {error && !editorOpen ? <FormError>{error}</FormError> : null}

      {editorOpen ? (
        <section className="mt-6 rounded-lg border border-line bg-paper-raised p-5">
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
        ) : skills.data.skills.length === 0 ? (
          <div className="rounded-lg border border-dashed border-line p-8 text-center">
            <h2 className="font-display text-xl font-semibold">还没有技能。</h2>
            <p className="mx-auto mt-2 max-w-md text-sm leading-relaxed text-ink-muted">
              把固定的操作规范沉淀成技能，再挂到负责相关回合的智能体上。
            </p>
          </div>
        ) : (
          <ul className="grid gap-4 lg:grid-cols-2">
            {skills.data.skills.map((skill) => (
              <li
                key={skill.id}
                className={`rounded-lg border border-line p-5 ${
                  skill.archived_at ? "bg-paper opacity-70" : "bg-paper-raised"
                }`}
              >
                <div className="flex flex-wrap items-start justify-between gap-2">
                  <div>
                    <h2 className="font-display text-lg font-semibold">
                      {skill.name}
                    </h2>
                    <p className="mt-1 text-sm text-ink-muted">
                      {skill.description || "没有写说明。"}
                    </p>
                  </div>
                  {skill.archived_at ? (
                    <span className="rounded-full border border-line px-2 py-0.5 font-mono text-[10px] uppercase tracking-wider text-ink-muted">
                      已归档
                    </span>
                  ) : null}
                </div>
                <pre className="mt-3 max-h-48 overflow-y-auto whitespace-pre-wrap break-words rounded-md border border-line bg-paper p-3 font-mono text-xs leading-relaxed text-ink-muted">
                  {skill.content}
                </pre>
                {canManage && !skill.archived_at ? (
                  <div className="mt-3 flex gap-3 text-sm">
                    <button
                      type="button"
                      className="font-medium text-ink-muted underline decoration-line underline-offset-4 hover:text-ink"
                      onClick={() => openEdit(skill)}
                    >
                      编辑
                    </button>
                    <button
                      type="button"
                      className="font-medium text-ink-muted underline decoration-line underline-offset-4 hover:text-danger"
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
