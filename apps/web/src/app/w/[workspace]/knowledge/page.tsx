"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useParams } from "next/navigation";
import { useState, type FormEvent } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { KnowledgeEntry } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { useKnowledge } from "@/lib/hooks/platform";
import { useKnowledgeIndexStatus } from "@/lib/hooks/platform-v2";
import { DangerConfirmDialog } from "@/components/ui/danger-confirm-dialog";
import {
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
  inputClass,
} from "@/components/ui/form";
import { NoticeBanner } from "@/components/ui/notice-banner";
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
  const isViewer = membership?.role === "viewer";

  const [search, setSearch] = useState("");
  const [appliedSearch, setAppliedSearch] = useState("");
  const [searchMode, setSearchMode] = useState("hybrid");
  const knowledge = useKnowledge(slug, appliedSearch, searchMode);
  const indexStatus = useKnowledgeIndexStatus(slug);
  const [reindexNotice, setReindexNotice] = useState<string | null>(null);
  const [reindexBusy, setReindexBusy] = useState(false);

  const [editorOpen, setEditorOpen] = useState(false);
  const [editing, setEditing] = useState<KnowledgeEntry | null>(null);
  const [title, setTitle] = useState("");
  const [body, setBody] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [archiveFor, setArchiveFor] = useState<KnowledgeEntry | null>(null);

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
      setArchiveFor(null);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "归档失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  async function rebuildIndex() {
    if (!window.confirm("重建整个工作区的语义索引？已有索引会逐步替换。")) {
      return;
    }
    setReindexBusy(true);
    setError(null);
    setReindexNotice(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/knowledge/reindex`,
        { method: "POST", body: { confirm: true } },
      );
      setReindexNotice(
        "重建任务已创建，后台会逐条索引；可以继续使用关键词检索。",
      );
      await queryClient.invalidateQueries({
        queryKey: ["knowledge-index", slug],
      });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "重建索引失败。");
    } finally {
      setReindexBusy(false);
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
    <div className="hp-rise">
      <div className="flex flex-wrap items-end justify-between gap-7">
        <div>
          <h1 className="max-w-[900px] overflow-hidden font-display text-[clamp(36px,4vw,52px)] font-medium leading-[1.08] tracking-[-0.045em]">
            <span className="hp-title-reveal">团队记忆。</span>
          </h1>
          <p className="mt-3.5 max-w-[650px] text-base leading-[1.65] text-ink-muted">
            每次运行都会自动检索这里的条目，并在预算内带入提示词。引用会记录到运行上，方便回看。
          </p>
        </div>
        {!isViewer ? (
          <button
            type="button"
            className={buttonPrimaryClass}
            onClick={openCreate}
          >
            新建记忆
          </button>
        ) : null}
      </div>

      {isViewer ? (
        <NoticeBanner>
          <strong>你是观察者，团队记忆对你只读。</strong>{" "}
          可以搜索和查看引用；新建、编辑和归档需要成员或管理员。
        </NoticeBanner>
      ) : null}

      {indexStatus.data && indexStatus.data.model !== "disabled" ? (
        <div className="mt-5 flex flex-wrap items-center justify-between gap-3 rounded-[14px] bg-paper-raised px-4 py-3">
          <div className="min-w-0">
            <p className="text-[13px] font-semibold">
              语义索引 · {indexStatus.data.model}
              <span className="ml-2 font-normal text-ink-muted">
                {indexStatus.data.dims} 维
              </span>
            </p>
            <p className="mt-0.5 text-[12px] text-ink-muted">
              已索引 {indexStatus.data.indexed} · 待处理{" "}
              {indexStatus.data.pending} · 失败 {indexStatus.data.failed}
              {indexStatus.data.failed > 0 ? " · 检索会自动回退关键词" : ""}
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            {reindexNotice ? (
              <span className="text-[12px] text-leaf">{reindexNotice}</span>
            ) : null}
            {canManage ? (
              <button
                type="button"
                onClick={rebuildIndex}
                disabled={reindexBusy}
                className={buttonSecondaryClass}
              >
                {reindexBusy ? "提交中…" : "重建索引"}
              </button>
            ) : null}
          </div>
        </div>
      ) : null}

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
        <select
          value={searchMode}
          onChange={(event) => setSearchMode(event.target.value)}
          className="rounded-[10px] border border-line bg-paper-raised px-3 py-2.5 text-sm"
          aria-label="检索方式"
        >
          <option value="hybrid">混合检索</option>
          <option value="semantic">语义检索</option>
          <option value="keyword">关键词</option>
        </select>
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

      {appliedSearch && knowledge.data ? (
        <p className="mt-3 text-[12px] text-ink-muted">
          检索方式：{knowledge.data.retrieval_mode ?? searchMode} · 索引状态：
          {knowledge.data.embedding_status ?? "unknown"}
        </p>
      ) : null}
      {error && !editorOpen && !archiveFor ? (
        <FormError>{error}</FormError>
      ) : null}

      {editorOpen ? (
        <section className="mt-6 rounded-[24px] bg-paper-raised p-6">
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
          <ul className="space-y-2.5">
            {knowledge.data.entries.map((entry) => (
              <li
                key={entry.id}
                className={`rounded-[18px] p-5 ${
                  entry.archived_at
                    ? "bg-paper-deep opacity-75"
                    : "bg-paper-raised"
                }`}
              >
                <div className="flex flex-wrap items-start justify-between gap-2">
                  <h2 className="text-[16px] font-semibold tracking-[-0.01em]">
                    {entry.title}
                  </h2>
                  <span className="rounded-full bg-paper-deep px-2.5 py-1 text-[11px] font-semibold text-ink-muted">
                    {entry.source_kind === "manual"
                      ? "手写"
                      : entry.source_kind === "issue"
                        ? "来自任务"
                        : "来自运行"}
                    {entry.archived_at ? " · 已归档" : ""}
                  </span>
                </div>
                <p className="mt-2 line-clamp-3 whitespace-pre-wrap text-[13px] leading-[1.65] text-ink-muted">
                  {entry.body}
                </p>
                <div className="mt-3 flex flex-wrap items-center gap-3 text-[12px] text-ink-muted">
                  <span>
                    {entry.created_by_name ? `${entry.created_by_name} · ` : ""}
                    更新于 {formatDateTime(entry.updated_at)}
                  </span>
                  <span>被引用 {entry.citation_count ?? 0} 次</span>
                  {entry.source_issue_id ? (
                    <a
                      href={`/w/${slug}/issues/${entry.source_issue_id}`}
                      className="font-semibold text-ember-strong hover:underline"
                    >
                      查看来源任务
                    </a>
                  ) : null}
                  {canEdit(entry) && !entry.archived_at ? (
                    <div className="ml-auto flex gap-3">
                      <button
                        type="button"
                        className="font-semibold text-ink-muted hover:text-ink"
                        onClick={() => openEdit(entry)}
                      >
                        编辑
                      </button>
                      <button
                        type="button"
                        className="font-semibold text-danger hover:underline"
                        disabled={busy}
                        onClick={() => {
                          setError(null);
                          setArchiveFor(entry);
                        }}
                      >
                        归档
                      </button>
                    </div>
                  ) : null}
                </div>
              </li>
            ))}
          </ul>
        )}
      </section>

      {archiveFor ? (
        <DangerConfirmDialog
          open
          icon="archive"
          title="归档这条记忆？"
          description="归档不是删除原文，而是让这条记忆退出后续检索。"
          targetTitle={archiveFor.title}
          targetMeta={`被引用 ${archiveFor.citation_count ?? 0} 次 · 更新于 ${formatDateTime(archiveFor.updated_at)}`}
          impacts={[
            "这条记忆会被标记为已归档。",
            "后续预检和运行不再自动检索或注入。",
          ]}
          retained={[
            "记忆原文与归档记录。",
            "历史运行中的引用、来源和交接证据。",
          ]}
          alternative={
            <>
              <strong className="font-semibold text-ink">只是内容过时？</strong>
              取消后选择「编辑」，更新内容并保留原有引用关系。
            </>
          }
          footnote="历史引用不会受影响"
          confirmLabel="归档记忆"
          pending={busy}
          error={error}
          onCancel={() => {
            setArchiveFor(null);
            setError(null);
          }}
          onConfirm={() => void archive(archiveFor)}
        />
      ) : null}
    </div>
  );
}
