"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { Comment } from "@/lib/api/types";
import { useComments } from "@/lib/hooks/collaboration";
import { formatDateTime } from "@/lib/issues";
import { HolderAvatar } from "@/components/ui/holder-avatar";
import {
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
  inputClass,
} from "@/components/ui/form";
import { CommentComposer } from "@/components/issues/comment-composer";

type CommentThreadProps = {
  slug: string;
  issueId: string;
  userId: string;
  role: string;
  active: boolean;
};

export function CommentThread({
  slug,
  issueId,
  userId,
  role,
  active,
}: CommentThreadProps) {
  const comments = useComments(slug, issueId, active);
  const queryClient = useQueryClient();
  const [error, setError] = useState<string | null>(null);
  const [editingID, setEditingID] = useState<string | null>(null);
  const [editBody, setEditBody] = useState("");
  const [confirmDelete, setConfirmDelete] = useState<string | null>(null);

  const canManage = role === "owner" || role === "admin";
  const items = [...(comments.data?.comments ?? [])].reverse();

  async function invalidate() {
    await queryClient.invalidateQueries({
      queryKey: ["comments", slug, issueId],
    });
  }

  async function saveEdit(comment: Comment) {
    const trimmed = editBody.trim();
    if (!trimmed) return;
    setError(null);
    try {
      await apiFetch<Comment>(
        `/api/workspaces/${encodeURIComponent(slug)}/issues/${encodeURIComponent(issueId)}/comments/${comment.id}`,
        { method: "PATCH", body: { body: trimmed } },
      );
      setEditingID(null);
      setEditBody("");
      await invalidate();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "编辑失败，请重试。");
    }
  }

  async function remove(comment: Comment) {
    setError(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/issues/${encodeURIComponent(issueId)}/comments/${comment.id}`,
        { method: "DELETE" },
      );
      setConfirmDelete(null);
      await invalidate();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "删除失败，请重试。");
    }
  }

  return (
    <div className="space-y-4">
      {comments.isPending ? (
        <p className="text-sm text-ink-muted">正在加载讨论…</p>
      ) : comments.isError ? (
        <div>
          <p className="text-sm text-ink-muted">讨论加载失败。</p>
          <button
            type="button"
            onClick={() => comments.refetch()}
            className="mt-2 text-sm font-medium text-ink underline decoration-line underline-offset-4"
          >
            重试
          </button>
        </div>
      ) : items.length === 0 ? (
        <p className="text-sm text-ink-muted">
          还没有评论。留下这一棒的上下文。
        </p>
      ) : (
        <ol className="space-y-4">
          {items.map((comment) => {
            const mine =
              comment.author_kind === "user" && comment.author_id === userId;
            const isSystem = comment.author_kind === "system";
            return (
              <li
                key={comment.id}
                id={`comment-${comment.id}`}
                className={isSystem ? "opacity-80" : undefined}
              >
                <div className="flex items-start gap-3">
                  {isSystem ? (
                    <span
                      aria-hidden="true"
                      className="mt-1 flex h-9 w-9 shrink-0 items-center justify-center rounded-full border border-line bg-paper font-mono text-[10px] text-ink-muted"
                    >
                      系统
                    </span>
                  ) : (
                    <HolderAvatar
                      kind={
                        comment.author_kind === "agent" ? "agent" : "member"
                      }
                      label={comment.author_label || "?"}
                      color={comment.author_color}
                      size="md"
                    />
                  )}
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-baseline gap-2">
                      <p className="text-sm font-medium">
                        {comment.author_label ||
                          (isSystem ? "系统" : "未知作者")}
                      </p>
                      <p className="font-mono text-[10px] uppercase tracking-wider text-ink-muted">
                        {formatDateTime(comment.created_at)}
                        {comment.edited_at ? " · 已编辑" : ""}
                      </p>
                    </div>

                    {editingID === comment.id ? (
                      <div className="mt-2 space-y-2">
                        <textarea
                          value={editBody}
                          onChange={(event) => setEditBody(event.target.value)}
                          maxLength={8000}
                          rows={3}
                          className={inputClass}
                        />
                        <div className="flex gap-2">
                          <button
                            type="button"
                            onClick={() => saveEdit(comment)}
                            className={buttonPrimaryClass}
                          >
                            保存
                          </button>
                          <button
                            type="button"
                            onClick={() => {
                              setEditingID(null);
                              setEditBody("");
                            }}
                            className={buttonSecondaryClass}
                          >
                            取消
                          </button>
                        </div>
                      </div>
                    ) : (
                      <p className="mt-1 whitespace-pre-wrap break-words text-sm leading-relaxed">
                        {comment.body}
                      </p>
                    )}

                    {!isSystem && editingID !== comment.id ? (
                      <div className="mt-1 flex flex-wrap gap-3 text-xs text-ink-muted">
                        {mine ? (
                          <button
                            type="button"
                            onClick={() => {
                              setEditingID(comment.id);
                              setEditBody(comment.body);
                            }}
                            className="hover:text-ink"
                          >
                            编辑
                          </button>
                        ) : null}
                        {mine || canManage ? (
                          confirmDelete === comment.id ? (
                            <span className="flex items-center gap-2">
                              <button
                                type="button"
                                onClick={() => remove(comment)}
                                className="font-medium text-danger hover:underline"
                              >
                                确认删除
                              </button>
                              <button
                                type="button"
                                onClick={() => setConfirmDelete(null)}
                                className="hover:text-ink"
                              >
                                取消
                              </button>
                            </span>
                          ) : (
                            <button
                              type="button"
                              onClick={() => setConfirmDelete(comment.id)}
                              className="hover:text-danger"
                            >
                              删除
                            </button>
                          )
                        ) : null}
                      </div>
                    ) : null}
                  </div>
                </div>
              </li>
            );
          })}
        </ol>
      )}

      {error ? <FormError>{error}</FormError> : null}

      <CommentComposer
        slug={slug}
        issueId={issueId}
        onPosted={() => invalidate()}
      />
    </div>
  );
}
