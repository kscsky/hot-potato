"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { CreateChatMessageResponse } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { useAgents, useDashboardIssues } from "@/lib/hooks/workspace-data";
import { useChat, useChatMessages } from "@/lib/hooks/platform-v2";
import { formatDateTime } from "@/lib/issues";
import {
  buttonPrimaryClass,
  inputClass,
  FormError,
} from "@/components/ui/form";
import {
  ErrorState,
  LoadingBlock,
  PageHeader,
  PermissionNotice,
} from "@/components/ui/platform";

export default function ChatThreadPage() {
  const params = useParams<{ workspace: string; id: string }>();
  const slug = params.workspace;
  const chatId = params.id;
  const me = useMe();
  const chat = useChat(slug, chatId);
  const messages = useChatMessages(slug, chatId);
  const agents = useAgents(slug);
  const issues = useDashboardIssues(slug);
  const queryClient = useQueryClient();
  const membership = me.data?.memberships.find(
    (item) => item.workspace_slug === slug,
  );
  const canWrite = membership?.role !== "viewer";

  const [body, setBody] = useState("");
  const [agentId, setAgentId] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [warning, setWarning] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [awaiting, setAwaiting] = useState(false);

  if (chat.isPending) {
    return (
      <div>
        <PageHeader title="正在打开会话。" />
        <LoadingBlock rows={3} />
      </div>
    );
  }
  if (chat.isError) {
    return (
      <div>
        <PageHeader title="会话暂时没接上。" />
        <ErrorState error={chat.error} onRetry={() => chat.refetch()} />
      </div>
    );
  }

  const session = chat.data;
  const issueTitle = session.issue_id
    ? issues.data?.issues.find((issue) => issue.id === session.issue_id)?.title
    : null;
  const messageList = [...(messages.data?.messages ?? [])].reverse();
  const agentOptions =
    agents.data?.agents.filter((agent) => agent.enabled) ?? [];
  const newest = messageList[messageList.length - 1];
  const isAwaiting = awaiting && newest?.author_kind === "user";

  async function send() {
    if (!body.trim()) return;
    setBusy(true);
    setError(null);
    setWarning(null);
    try {
      const result = await apiFetch<CreateChatMessageResponse>(
        `/api/workspaces/${encodeURIComponent(slug)}/chats/${encodeURIComponent(chatId)}/messages`,
        {
          method: "POST",
          body: { body, agent_id: agentId || undefined },
        },
      );
      setBody("");
      if (result.invocation) {
        setAwaiting(true);
      } else {
        setAwaiting(false);
        if (result.warning) {
          setWarning(
            result.warning === "chat_issue_required"
              ? "只有关联任务的会话才能调用智能体。"
              : result.warning === "quota_exceeded"
                ? "今天的运行配额已经用尽。"
                : "智能体调用没有启动，请稍后重试。",
          );
        }
      }
      await queryClient.invalidateQueries({
        queryKey: ["chat-messages", slug, chatId],
      });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "发送失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="hp-rise">
      <Link
        href={`/w/${slug}/chats`}
        className="text-[13px] font-semibold text-ink-muted hover:text-ink"
      >
        ← Chat
      </Link>
      <div className="mt-3.5">
        <PageHeader
          title={session.title}
          subtitle={
            session.issue_id
              ? `关联任务：${issueTitle ?? "已删除的任务"} · 会话不占用路线名额`
              : "未关联任务 · 会话不占用路线名额"
          }
          actions={
            session.issue_id ? (
              <Link
                href={`/w/${slug}/issues/${session.issue_id}`}
                className="text-[13px] font-semibold text-ember-strong"
              >
                打开关联任务 →
              </Link>
            ) : null
          }
        />
      </div>

      {session.archived_at ? (
        <PermissionNotice>会话已归档，只能查看历史消息。</PermissionNotice>
      ) : null}
      {!canWrite ? (
        <PermissionNotice>观察者不能发送消息。</PermissionNotice>
      ) : null}
      {error ? <FormError>{error}</FormError> : null}
      {warning ? (
        <div className="mt-4 rounded-[10px] bg-warning-soft px-3 py-2.5 text-sm text-warning-ink">
          {warning}
        </div>
      ) : null}

      <div className="mt-5 rounded-[18px] bg-paper-raised">
        <div className="border-b border-line px-5 py-3">
          <p className="text-[12px] text-ink-muted">
            创建于 {formatDateTime(session.created_at)} · 更新于{" "}
            {formatDateTime(session.updated_at)}
          </p>
        </div>
        <div className="max-h-[56vh] min-h-[240px] overflow-y-auto px-4 py-4">
          {messages.isPending ? (
            <LoadingBlock rows={3} />
          ) : messages.isError ? (
            <ErrorState
              error={messages.error}
              onRetry={() => messages.refetch()}
            />
          ) : messageList.length === 0 ? (
            <div className="py-12 text-center text-sm text-ink-muted">
              还没有消息。先问一个问题，或从任务里发起一次具体讨论。
            </div>
          ) : (
            <ul className="space-y-3">
              {messageList.map((message) => (
                <li
                  key={message.id}
                  className={`flex gap-3 ${
                    message.author_kind === "user" ? "flex-row-reverse" : ""
                  }`}
                >
                  <span
                    className={`mt-0.5 inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-full text-[12px] font-semibold ${
                      message.author_kind === "agent"
                        ? "bg-teal-soft text-ember-strong"
                        : "bg-paper-deep text-ink"
                    }`}
                  >
                    {(message.author_label || message.author_kind).slice(0, 1)}
                  </span>
                  <div
                    className={`max-w-[78%] rounded-[14px] px-3.5 py-3 ${
                      message.author_kind === "user"
                        ? "bg-ember text-white"
                        : "bg-paper text-ink"
                    }`}
                  >
                    <div
                      className={`flex flex-wrap items-center gap-2 text-[11px] ${
                        message.author_kind === "user"
                          ? "text-white/70"
                          : "text-ink-muted"
                      }`}
                    >
                      <strong>{message.author_label}</strong>
                      <span>
                        {message.author_kind === "agent" ? "智能体" : "成员"} ·{" "}
                        {formatDateTime(message.created_at)}
                      </span>
                    </div>
                    <p className="mt-1.5 whitespace-pre-wrap text-sm leading-relaxed">
                      {message.body}
                    </p>
                    {message.author_kind === "agent" &&
                    message.invocation_id ? (
                      <p className="mt-2 text-[11px] text-ink-muted">
                        invocation · {message.invocation_id.slice(0, 8)}
                      </p>
                    ) : null}
                  </div>
                </li>
              ))}
              {isAwaiting ? (
                <li className="flex gap-3">
                  <span className="mt-0.5 inline-flex h-8 w-8 items-center justify-center rounded-full bg-teal-soft text-[12px] font-semibold text-ember-strong hp-pulse">
                    ·
                  </span>
                  <div className="rounded-[14px] bg-paper px-3.5 py-3 text-sm text-ink-muted">
                    智能体正在回复…
                    <span className="ml-1 inline-flex gap-0.5">
                      <span className="hp-pulse">·</span>
                      <span className="hp-pulse">·</span>
                      <span className="hp-pulse">·</span>
                    </span>
                  </div>
                </li>
              ) : null}
            </ul>
          )}
        </div>

        <div className="border-t border-line p-4">
          <div className="flex flex-wrap items-center gap-2">
            <label
              className="text-[12px] font-semibold text-ink-muted"
              htmlFor="chat-agent"
            >
              回复智能体
            </label>
            <select
              id="chat-agent"
              value={agentId}
              onChange={(event) => setAgentId(event.target.value)}
              disabled={
                !canWrite || Boolean(session.archived_at) || !session.issue_id
              }
              className={`${inputClass} mt-0 w-auto min-w-[180px]`}
            >
              <option value="">只发言，不调用智能体</option>
              {agentOptions.map((agent) => (
                <option key={agent.id} value={agent.id}>
                  {agent.name} · {agent.runtime_online ? "在线" : "离线"}
                </option>
              ))}
            </select>
            {!session.issue_id ? (
              <span className="text-[11px] text-ink-muted">
                关联任务后才能调用智能体
              </span>
            ) : null}
          </div>
          <textarea
            value={body}
            onChange={(event) => setBody(event.target.value)}
            onKeyDown={(event) => {
              if ((event.metaKey || event.ctrlKey) && event.key === "Enter") {
                event.preventDefault();
                void send();
              }
            }}
            rows={3}
            disabled={!canWrite || Boolean(session.archived_at)}
            placeholder="写一条消息… ⌘/Ctrl+Enter 发送"
            className={inputClass}
          />
          <div className="mt-2 flex flex-wrap items-center justify-between gap-2">
            <span className="text-[11px] text-ink-muted">
              8000 字以内 · 每人每分钟最多 20 条
            </span>
            <button
              type="button"
              onClick={send}
              disabled={
                !canWrite ||
                Boolean(session.archived_at) ||
                busy ||
                !body.trim()
              }
              className={buttonPrimaryClass}
            >
              {busy ? "发送中…" : "发送"}
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
