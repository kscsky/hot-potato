"use client";

import { useState, type FormEvent } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { Comment } from "@/lib/api/types";
import {
  buttonPrimaryClass,
  FormError,
  inputClass,
} from "@/components/ui/form";

type CommentComposerProps = {
  slug: string;
  issueId: string;
  onPosted: () => void | Promise<void>;
};

export function CommentComposer({
  slug,
  issueId,
  onPosted,
}: CommentComposerProps) {
  const [body, setBody] = useState("");
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const trimmed = body.trim();
    if (!trimmed) return;
    setPending(true);
    setError(null);
    try {
      await apiFetch<Comment>(
        `/api/workspaces/${encodeURIComponent(slug)}/issues/${encodeURIComponent(issueId)}/comments`,
        { method: "POST", body: { body: trimmed } },
      );
      setBody("");
      await onPosted();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "发送失败，请重试。");
    } finally {
      setPending(false);
    }
  }

  return (
    <form onSubmit={submit} className="space-y-2">
      <label htmlFor="comment-body" className="sr-only">
        评论正文
      </label>
      <textarea
        id="comment-body"
        value={body}
        onChange={(event) => setBody(event.target.value)}
        maxLength={8000}
        rows={3}
        placeholder="写下这一棒的上下文、问题或下一步。"
        className={inputClass}
      />
      {error ? <FormError>{error}</FormError> : null}
      <div className="flex items-center justify-between gap-3">
        <p className="font-mono text-[10px] text-ink-muted">
          {body.length}/8000
        </p>
        <button
          type="submit"
          className={buttonPrimaryClass}
          disabled={pending || body.trim() === ""}
        >
          {pending ? "正在发送…" : "发表评论"}
        </button>
      </div>
    </form>
  );
}
