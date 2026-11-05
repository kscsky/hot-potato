"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useParams } from "next/navigation";
import { useState, type FormEvent } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { KnowledgeEntry } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { useKnowledge } from "@/lib/hooks/platform";
import {
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
  inputClass,
} from "@/components/ui/form";
import { formatDateTime } from "@/lib/issues";

export default function KnowledgePage() {
  const params = useParams<{ workspace: string }>();
  const slug = params.workspace;
  const me = useMe();
  const queryClient = useQueryClient();
  const membership = me.data?.memberships.find(
    (item) => item.workspace_slug === slug,
  );
  const canManage =
    membership?.role === "owner" || membership?.role === "admin";

  const [search, setSearch] = useState("");
  const [appliedSearch, setAppliedSearch] = useState("");
  const knowledge = useKnowledge(slug, appliedSearch);

  const [editorOpen, setEditorOpen] = useState(false);
  const [editing, setEditing] = useState<KnowledgeEntry | null>(null);
  const [title, setTitle] = useState("");
  const [body, setBody] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  function openCreate() {
    setEditing(null);
    setTitle("");
    setBody("");
    setError(null);
    setEditorOpen(true);
  }

  function openEdit(entry: KnowledgeEntry) {
    setEditing(entry);
    setTitle(entry.title);
    setBody(entry.body);
    setError(null);
    setEditorOpen(true);
  }

  async function save() {
    setBusy(true);
    setError(null);
    try {
      const path = editing
        ? `/api/workspaces/${encodeURIComponent(slug)}/knowledge/${encodeURIComponent(editing.id)}`
        : `/api/workspaces/${encodeURIComponent(slug)}/knowledge`;
      await apiFetch(path, {
        method: editing ? "PATCH" : "POST",
        body: { title, body },
      });
      await queryClient.invalidateQueries({ queryKey: ["knowledge", slug] });
      setEditorOpen(false);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "保存失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  async function archive(entry: KnowledgeEntry) {
    setBusy(true);
    setError(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/knowledge/${encodeURIComponent(entry.id)}/archive`,
        { method: "POST" },
      );
      await queryClient.invalidateQueries({ queryKey: ["knowledge", slug] });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "归档失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  function canEdit(entry: KnowledgeEntry) {
    return canManage || entry.created_by === me.data?.user.id;
  }

  function submitSearch(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setAppliedSearch(search.trim());
  }

  return (
    <div>
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <p className="font-mono text-[11px] uppercase tracking-[0.16em] text-potato">
            工作区
          </p>
          <h1 className="mt-2 font-display text-3xl font-semibold tracking-tight">
            团队记忆。
          </h1>
          <p className="mt-2 max-w-2xl leading-relaxed text-ink-muted">
            每次运行都会自动检索这里的条目，并在预算内带入提示词。引用会记录到运行上，方便回看。
          </p>
        </div>
        <button
          type="button"
          className={buttonPrimaryClass}
          onClick={openCreate}
        >
          新建记忆
        </button>
      </div>

      <form onSubmit={submitSearch} className="mt-6 flex flex-wrap gap-2">
        <label htmlFor="knowledge-search" className="sr-only">
          搜索团队记忆
        </label>
        <input
          id="knowledge-search"
          value={search}
          onChange={(event) => setSearch(event.target.value)}
          placeholder="搜索标题或内容"
          className={`${inputClass} mt-0 flex-1`}
        />
        <button type="submit" className={buttonSecondaryClass}>
          搜索
        </button>
        {appliedSearch ? (
          <button
            type="button"
            className={buttonSecondaryClass}
            onClick={() => {
              setSearch("");
              setAppliedSearch("");
            }}
          >
            清除
          </button>
        ) : null}
      </form>

      {error && !editorOpen ? <FormError>{error}</FormError> : null}

      {editorOpen ? (
        <section className="mt-6 rounded-lg border border-line bg-paper-raised p-5">
          <h2 className="font-display text-xl font-semibold">
            {editing ? "编辑记忆" : "新建记忆"}
          </h2>
          <div className="mt-4">
            <label
              htmlFor="knowledge-title"
              className="block text-sm font-medium"
            >
              标题
            </label>
            <input
              id="knowledge-title"
              value={title}
              onChange={(event) => setTitle(event.target.value)}
              maxLength={160}
              className={inputClass}
            />
          </div>
          <div className="mt-3">
            <label
              htmlFor="knowledge-body"
              className="block text-sm font-medium"
            >
              内容
            </label>
            <textarea
              id="knowledge-body"
              value={body}
              onChange={(event) => setBody(event.target.value)}
              maxLength={20000}
              rows={8}
              className={inputClass}
            />
          </div>
          {error ? <FormError>{error}</FormError> : null}
          <div className="mt-4 flex gap-2">
            <button
              type="button"
              className={buttonPrimaryClass}
              disabled={busy || title.trim() === "" || body.trim() === ""}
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
        {knowledge.isPending ? (
          <div className="grid gap-4 md:grid-cols-2" aria-busy="true">
            <div className="h-40 animate-pulse rounded-lg bg-line/40" />
            <div className="h-40 animate-pulse rounded-lg bg-line/40" />
          </div>
        ) : knowledge.isError ? (
          <div className="rounded-lg border border-line bg-paper-raised p-6">
            <p className="text-ink-muted">团队记忆加载失败。</p>
            <button
              type="button"
              onClick={() => knowledge.refetch()}
              className="mt-3 rounded-md border border-line bg-paper px-3 py-2 text-sm font-medium hover:border-potato"
            >
              重试
            </button>
          </div>
        ) : knowledge.data.entries.length === 0 ? (
          <div className="rounded-lg border border-dashed border-line p-8 text-center">
            <h2 className="font-display text-xl font-semibold">
              {appliedSearch ? "没有匹配的记忆。" : "还没有团队记忆。"}
            </h2>
            <p className="mx-auto mt-2 max-w-md text-sm leading-relaxed text-ink-muted">
              {appliedSearch
                ? "换个关键词，或者清除搜索查看全部。"
                : "把反复踩过的坑和固定的规范放进来，之后每个智能体回合都会自动带上。"}
            </p>
          </div>
        ) : (
          <ul className="grid gap-4 lg:grid-cols-2">
            {knowledge.data.entries.map((entry) => (
              <li
                key={entry.id}
                className={`rounded-lg border border-line p-5 ${
                  entry.archived_at ? "bg-paper opacity-70" : "bg-paper-raised"
                }`}
              >
                <div className="flex flex-wrap items-start justify-between gap-2">
                  <h2 className="font-display text-lg font-semibold">
                    {entry.title}
                  </h2>
                  <span className="rounded-full border border-line px-2 py-0.5 font-mono text-[10px] uppercase tracking-wider text-ink-muted">
                    {entry.source_kind === "manual"
                      ? "手写"
                      : entry.source_kind === "issue"
                        ? "来自任务"
                        : "来自运行"}
                    {entry.archived_at ? " · 已归档" : ""}
                  </span>
                </div>
                <p className="mt-2 line-clamp-4 whitespace-pre-wrap text-sm leading-relaxed text-ink-muted">
                  {entry.body}
                </p>
                <p className="mt-2 font-mono text-[10px] uppercase tracking-wider text-ink-muted">
                  更新于 {formatDateTime(entry.updated_at)}
                </p>
                {canEdit(entry) && !entry.archived_at ? (
                  <div className="mt-3 flex gap-3 text-sm">
                    <button
                      type="button"
                      className="font-medium text-ink-muted underline decoration-line underline-offset-4 hover:text-ink"
                      onClick={() => openEdit(entry)}
                    >
                      编辑
                    </button>
                    <button
                      type="button"
                      className="font-medium text-ink-muted underline decoration-line underline-offset-4 hover:text-danger"
                      disabled={busy}
                      onClick={() => archive(entry)}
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
