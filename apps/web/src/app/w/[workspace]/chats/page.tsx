"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { ChatSession } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { useDashboardIssues } from "@/lib/hooks/workspace-data";
import { useChats } from "@/lib/hooks/platform-v2";
import { formatDateTime } from "@/lib/issues";
import {
  buttonGhostClass,
  buttonPrimaryClass,
  FormError,
  inputClass,
} from "@/components/ui/form";
import {
  Card,
  CardHead,
  EmptyState,
  ErrorState,
  LoadingBlock,
  PageHeader,
  PermissionNotice,
  Pill,
} from "@/components/ui/platform";

export default function ChatsPage() {
  const params = useParams<{ workspace: string }>();
  const slug = params.workspace;
  const me = useMe();
  const chats = useChats(slug);
  const issues = useDashboardIssues(slug);
  const queryClient = useQueryClient();
  const membership = me.data?.memberships.find(
    (item) => item.workspace_slug === slug,
  );
  const canWrite = membership?.role !== "viewer";

  const [createOpen, setCreateOpen] = useState(false);
  const [title, setTitle] = useState("");
  const [issueId, setIssueId] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const issueTitles = new Map(
    (issues.data?.issues ?? []).map((issue) => [issue.id, issue.title]),
  );

  async function createChat() {
    setBusy(true);
    setError(null);
    try {
      const created = await apiFetch<ChatSession>(
        `/api/workspaces/${encodeURIComponent(slug)}/chats`,
        { method: "POST", body: { title, issue_id: issueId } },
      );
      await queryClient.invalidateQueries({ queryKey: ["chats", slug] });
      window.location.assign(`/w/${slug}/chats/${created.id}`);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "创建失败，请重试。");
      setBusy(false);
    }
  }

  if (chats.isPending) {
    return (
      <div>
        <PageHeader title="直接聊。" subtitle="加载完成前不显示半截会话。" />
        <LoadingBlock rows={3} label="正在加载，不会闪烁或显示半截内容。" />
      </div>
    );
  }

  const sessions = chats.data?.sessions ?? [];

  return (
    <div className="hp-rise">
      <PageHeader
        title="直接聊。"
        subtitle="和智能体直接对话；会话不占用路线名额，也不会推进任务回合。"
        actions={
          canWrite ? (
            <button
              type="button"
              className={buttonPrimaryClass}
              onClick={() => setCreateOpen(true)}
            >
              新会话
            </button>
          ) : null
        }
      />

      {!canWrite ? (
        <PermissionNotice>
          观察者可以查看会话，但不能发送消息或创建新会话。评论仍然可以写。
        </PermissionNotice>
      ) : null}
      {error ? <FormError>{error}</FormError> : null}

      {createOpen ? (
        <Card className="mt-5 max-w-[720px]">
          <CardHead title="新会话" meta="CHAT" />
          <div className="mt-4 grid gap-4 sm:grid-cols-2">
            <label className="block text-[13px] font-semibold sm:col-span-2">
              标题
              <input
                value={title}
                onChange={(event) => setTitle(event.target.value)}
                placeholder="例如：发布计划讨论"
                className={inputClass}
              />
            </label>
            <label className="block text-[13px] font-semibold sm:col-span-2">
              关联任务
              <select
                value={issueId}
                onChange={(event) => setIssueId(event.target.value)}
                className={inputClass}
              >
                <option value="">不关联</option>
                {(issues.data?.issues ?? []).map((issue) => (
                  <option key={issue.id} value={issue.id}>
                    {issue.title}
                  </option>
                ))}
              </select>
              <span className="mt-1 block text-[12px] font-normal text-ink-muted">
                只有关联任务的会话才能调用智能体。
              </span>
            </label>
          </div>
          <div className="mt-4 flex gap-2.5">
            <button
              type="button"
              onClick={createChat}
              disabled={busy || !title.trim()}
              className={buttonPrimaryClass}
            >
              {busy ? "创建中…" : "创建会话"}
            </button>
            <button
              type="button"
              onClick={() => setCreateOpen(false)}
              className={buttonGhostClass}
            >
              取消
            </button>
          </div>
        </Card>
      ) : null}

      <div className="mt-5">
        {chats.isError ? (
          <ErrorState error={chats.error} onRetry={() => chats.refetch()} />
        ) : sessions.length === 0 ? (
          <EmptyState
            icon="◌"
            title="还没有会话。"
            copy="把问题直接抛给智能体；它不会改变任务路线，也不会产生交接。"
            action={
              canWrite ? (
                <button
                  type="button"
                  className={buttonPrimaryClass}
                  onClick={() => setCreateOpen(true)}
                >
                  开始第一个会话
                </button>
              ) : undefined
            }
          />
        ) : (
          <div className="overflow-hidden rounded-[18px] bg-paper-raised">
            <ul className="divide-y divide-line">
              {sessions.map((session) => (
                <li key={session.id}>
                  <Link
                    href={`/w/${slug}/chats/${session.id}`}
                    className="flex flex-wrap items-center gap-3 px-5 py-4 transition-colors hover:bg-paper"
                  >
                    <span className="inline-flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-teal-soft font-display text-[15px] font-semibold text-ember-strong">
                      {session.title.slice(0, 1)}
                    </span>
                    <span className="min-w-0 flex-1">
                      <span className="flex flex-wrap items-center gap-2">
                        <strong className="truncate text-[15px]">
                          {session.title}
                        </strong>
                        {session.archived_at ? <Pill>已归档</Pill> : null}
                        {session.unread_count > 0 ? (
                          <Pill tone="info">{session.unread_count} 未读</Pill>
                        ) : null}
                      </span>
                      <span className="mt-0.5 block truncate text-[12px] text-ink-muted">
                        {session.issue_id
                          ? (issueTitles.get(session.issue_id) ?? "关联任务")
                          : "未关联任务"}
                        {" · "}更新于 {formatDateTime(session.updated_at)}
                      </span>
                    </span>
                    <span className="text-[12px] text-ink-muted">打开 →</span>
                  </Link>
                </li>
              ))}
            </ul>
          </div>
        )}
      </div>
    </div>
  );
}
