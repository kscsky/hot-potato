"use client";

import { useState, type FormEvent } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { Comment } from "@/lib/api/types";
import { useAgents } from "@/lib/hooks/workspace-data";
import {
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
  inputClass,
} from "@/components/ui/form";
import { Pill } from "@/components/ui/platform";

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
  const agents = useAgents(slug);
  const [body, setBody] = useState("");
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [mentionOpen, setMentionOpen] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const trimmed = body.trim();
    if (!trimmed) return;
    setPending(true);
    setError(null);
    setNotice(null);
    try {
      const comment = await apiFetch<Comment>(
        `/api/workspaces/${encodeURIComponent(slug)}/issues/${encodeURIComponent(issueId)}/comments`,
        { method: "POST", body: { body: trimmed } },
      );
      setBody("");
      setMentionOpen(false);
      const invocations = comment.invocations ?? [];
      if (invocations.length > 0) {
        setNotice(
          `已触发 ${invocations.length} 个智能体：${invocations
            .map((item) => item.agent_name)
            .join("、")}`,
        );
      } else if ((comment.mention_warnings ?? []).length > 0) {
        const warning = comment.mention_warnings?.[0];
        setNotice(
          warning?.code === "rate_limited"
            ? `${warning.agent_name} 5 分钟内被触发太多次，先没有启动。`
            : warning?.code === "quota_exceeded"
              ? "今天的运行配额已经用尽，评论已保存。"
              : `${warning?.agent_name ?? "智能体"} 没有启动，评论已保存。`,
        );
      }
      await onPosted();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "发送失败，请重试。");
    } finally {
      setPending(false);
    }
  }

  function insertMention(name: string) {
    setBody((current) =>
      current.trim().length === 0
        ? `@${name} `
        : `${current.replace(/\s+$/, "")} @${name} `,
    );
    setMentionOpen(false);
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
      <p className="text-[11px] text-ink-muted">
        @智能体
        默认只回答；写「接手这一棒」才会生成待审核交接，写「新建任务」才会按模板开新任务。
      </p>
      {mentionOpen ? (
        <div className="rounded-[12px] bg-paper-raised p-2.5">
          <p className="px-1 pb-1.5 text-[12px] font-semibold">提及智能体</p>
          <div className="flex flex-wrap gap-1.5">
            {(agents.data?.agents ?? [])
              .filter((agent) => agent.enabled)
              .map((agent) => (
                <button
                  key={agent.id}
                  type="button"
                  onClick={() => insertMention(agent.name)}
                  className="inline-flex items-center gap-1.5 rounded-full bg-paper-deep px-2.5 py-1 text-[12px] font-semibold hover:bg-line"
                >
                  @{agent.name}
                  <span className="font-normal text-ink-muted">
                    {agent.runtime_online ? "在线" : "离线"}
                  </span>
                </button>
              ))}
            {(agents.data?.agents ?? []).filter((agent) => agent.enabled)
              .length === 0 ? (
              <p className="px-1 text-[12px] text-ink-muted">
                没有启用的智能体。
              </p>
            ) : null}
          </div>
          <p className="mt-2 px-1 text-[11px] text-ink-muted">
            单条评论最多触发 3 个；同一智能体 5 分钟内最多 3 次。
          </p>
        </div>
      ) : null}
      {error ? <FormError>{error}</FormError> : null}
      {notice ? (
        <div className="rounded-[10px] bg-success-soft px-3 py-2 text-[12px] text-leaf">
          {notice}
        </div>
      ) : null}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2">
          <p className="font-mono text-[10px] text-ink-muted">
            {body.length}/8000
          </p>
          <button
            type="button"
            onClick={() => setMentionOpen((value) => !value)}
            className={buttonSecondaryClass}
          >
            @ 智能体
          </button>
          <Pill>{body.includes("@") ? "会解析 @" : "手动提及"}</Pill>
        </div>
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
