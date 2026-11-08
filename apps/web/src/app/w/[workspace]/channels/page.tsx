"use client";

import { useParams } from "next/navigation";
import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { ChannelConnection } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { useAgents, useDashboardIssues } from "@/lib/hooks/workspace-data";
import { useChannels } from "@/lib/hooks/platform-v2";
import { formatDateTime } from "@/lib/issues";
import {
  buttonGhostClass,
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
  inputClass,
} from "@/components/ui/form";
import {
  Card,
  CardHead,
  ErrorState,
  LoadingBlock,
  PageHeader,
  PermissionNotice,
  Pill,
} from "@/components/ui/platform";

type ChannelDraft = {
  teamId: string;
  channelId: string;
  issueId: string;
  agentId: string;
  botToken: string;
  signingSecret: string;
};

const emptyDraft: ChannelDraft = {
  teamId: "",
  channelId: "",
  issueId: "",
  agentId: "",
  botToken: "",
  signingSecret: "",
};

export default function ChannelsPage() {
  const params = useParams<{ workspace: string }>();
  const slug = params.workspace;
  const me = useMe();
  const channels = useChannels(slug);
  const issues = useDashboardIssues(slug);
  const agents = useAgents(slug);
  const queryClient = useQueryClient();
  const membership = me.data?.memberships.find(
    (item) => item.workspace_slug === slug,
  );
  const canManage =
    membership?.role === "owner" || membership?.role === "admin";

  const [connectOpen, setConnectOpen] = useState(false);
  const [draft, setDraft] = useState<ChannelDraft>(emptyDraft);
  const [editing, setEditing] = useState<ChannelConnection | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const issueTitles = new Map(
    (issues.data?.issues ?? []).map((issue) => [issue.id, issue.title]),
  );
  const agentNames = new Map(
    (agents.data?.agents ?? []).map((agent) => [agent.id, agent.name]),
  );

  async function connect() {
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/channels`,
        {
          method: "POST",
          body: {
            provider: "slack",
            external_team_id: draft.teamId,
            external_channel_id: draft.channelId,
            default_issue_id: draft.issueId,
            default_agent_id: draft.agentId,
            bot_token: draft.botToken,
            signing_secret: draft.signingSecret,
          },
        },
      );
      setConnectOpen(false);
      setDraft(emptyDraft);
      await queryClient.invalidateQueries({ queryKey: ["channels", slug] });
      setNotice("Slack 已连接。把事件回调地址填到 Slack App 后即可接收消息。");
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "连接失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  async function update(
    channel: ChannelConnection,
    patch: Record<string, unknown>,
  ) {
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/channels/${encodeURIComponent(channel.id)}`,
        { method: "PATCH", body: patch },
      );
      await queryClient.invalidateQueries({ queryKey: ["channels", slug] });
      setEditing(null);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "更新失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  async function test(channel: ChannelConnection) {
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/channels/${encodeURIComponent(channel.id)}/test`,
        { method: "POST" },
      );
      setNotice("测试消息已送达 Slack。");
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "测试消息发送失败。");
    } finally {
      setBusy(false);
    }
  }

  async function disconnect(channel: ChannelConnection) {
    if (!window.confirm(`断开 ${channel.external_channel_id}？之后不再接收消息。`)) {
      return;
    }
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/channels/${encodeURIComponent(channel.id)}`,
        { method: "DELETE" },
      );
      await queryClient.invalidateQueries({ queryKey: ["channels", slug] });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "断开失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  if (channels.isPending) {
    return (
      <div>
        <PageHeader title="消息从哪儿进来。" subtitle="加载完成前不显示半截列表。" />
        <LoadingBlock rows={3} label="正在加载，不会闪烁或显示半截内容。" />
      </div>
    );
  }

  const channelList = channels.data?.channels ?? [];

  return (
    <div className="hp-rise">
      <PageHeader
        title="消息从哪儿进来。"
        subtitle="把 Slack 频道接到工作区；外部消息会变成一次可控的智能体调用。"
        actions={
          canManage ? (
            <button
              type="button"
              className={buttonPrimaryClass}
              onClick={() => {
                setConnectOpen(true);
                setError(null);
                setNotice(null);
              }}
            >
              连接新渠道
            </button>
          ) : null
        }
      />

      {!canManage ? (
        <PermissionNotice>
          频道连接只对工作区所有者和管理员开放。你可以查看任务和智能体，但凭据与映射需要管理权限。
        </PermissionNotice>
      ) : null}
      {notice ? (
        <div className="mt-5 rounded-[12px] bg-success-soft px-4 py-3 text-sm text-leaf">
          {notice}
        </div>
      ) : null}
      {error ? <FormError>{error}</FormError> : null}

      {connectOpen ? (
        <Card className="mt-5 max-w-[780px]">
          <CardHead title="连接 Slack" meta="SLACK" />
          <p className="mt-2 text-[13px] leading-relaxed text-ink-muted">
            需要 Slack App 的 Bot Token 与 Signing Secret。凭据服务端加密保存，不会回显。
          </p>
          <div className="mt-4 grid gap-4 sm:grid-cols-2">
            <label className="block text-[13px] font-semibold">
              Team ID
              <input
                value={draft.teamId}
                onChange={(event) => setDraft({ ...draft, teamId: event.target.value })}
                placeholder="T012345"
                className={inputClass}
              />
            </label>
            <label className="block text-[13px] font-semibold">
              Channel ID
              <input
                value={draft.channelId}
                onChange={(event) => setDraft({ ...draft, channelId: event.target.value })}
                placeholder="C012345"
                className={inputClass}
              />
            </label>
            <label className="block text-[13px] font-semibold">
              默认任务
              <select
                value={draft.issueId}
                onChange={(event) => setDraft({ ...draft, issueId: event.target.value })}
                className={inputClass}
              >
                <option value="">不指定</option>
                {(issues.data?.issues ?? []).map((issue) => (
                  <option key={issue.id} value={issue.id}>
                    {issue.title}
                  </option>
                ))}
              </select>
            </label>
            <label className="block text-[13px] font-semibold">
              默认智能体
              <select
                value={draft.agentId}
                onChange={(event) => setDraft({ ...draft, agentId: event.target.value })}
                className={inputClass}
              >
                <option value="">不指定</option>
                {(agents.data?.agents ?? []).map((agent) => (
                  <option key={agent.id} value={agent.id}>
                    {agent.name}
                  </option>
                ))}
              </select>
            </label>
            <label className="block text-[13px] font-semibold">
              Bot Token
              <input
                type="password"
                value={draft.botToken}
                onChange={(event) => setDraft({ ...draft, botToken: event.target.value })}
                placeholder="xoxb-…"
                className={inputClass}
              />
            </label>
            <label className="block text-[13px] font-semibold">
              Signing Secret
              <input
                type="password"
                value={draft.signingSecret}
                onChange={(event) =>
                  setDraft({ ...draft, signingSecret: event.target.value })
                }
                className={inputClass}
              />
            </label>
          </div>
          <div className="mt-4 flex gap-2.5">
            <button
              type="button"
              onClick={connect}
              disabled={
                busy ||
                !draft.teamId.trim() ||
                !draft.channelId.trim() ||
                !draft.botToken.trim() ||
                !draft.signingSecret.trim()
              }
              className={buttonPrimaryClass}
            >
              {busy ? "连接中…" : "保存连接"}
            </button>
            <button type="button" onClick={() => setConnectOpen(false)} className={buttonGhostClass}>
              取消
            </button>
          </div>
        </Card>
      ) : null}

      {channels.isError ? (
        <ErrorState error={channels.error} onRetry={() => channels.refetch()} />
      ) : null}

      <div className="mt-5 grid gap-4 lg:grid-cols-2">
        <Card>
          <CardHead title="Slack" meta="已接入" actions={<Pill tone="ok">v1</Pill>} />
          <p className="mt-2 text-[13px] leading-relaxed text-ink-muted">
            频道里 @ 或指定消息会进入默认任务，Agent 的回复会回到原线程。
          </p>
          {channelList.length === 0 ? (
            <div className="mt-4 rounded-[12px] bg-paper p-4 text-sm text-ink-muted">
              还没有连接任何 Slack 频道。
            </div>
          ) : (
            <div className="mt-3 space-y-2">
              {channelList.map((channel) => (
                <div key={channel.id} className="rounded-[12px] bg-paper p-3.5">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <strong className="text-[14px]">
                      {channel.external_channel_id}
                    </strong>
                    <Pill
                      tone={
                        channel.status === "connected"
                          ? "ok"
                          : channel.status === "invalid"
                            ? "danger"
                            : "warn"
                      }
                    >
                      {channel.status === "connected"
                        ? "已连接"
                        : channel.status === "invalid"
                          ? "凭据失效"
                          : "已停用"}
                    </Pill>
                  </div>
                  <p className="mt-1 text-[12px] text-ink-muted">
                    Team {channel.external_team_id} · 创建于 {formatDateTime(channel.created_at)}
                  </p>
                  <p className="mt-1.5 text-[12px] text-ink-muted">
                    默认任务：{issueTitles.get(channel.default_issue_id ?? "") ?? "未指定"} · 默认智能体：
                    {agentNames.get(channel.default_agent_id ?? "") ?? "未指定"}
                  </p>
                  {channel.last_error ? (
                    <p className="mt-1.5 text-[12px] text-danger">{channel.last_error}</p>
                  ) : null}
                  {canManage ? (
                    <div className="mt-3 flex flex-wrap gap-2">
                      <button
                        type="button"
                        onClick={() => test(channel)}
                        disabled={busy}
                        className={buttonSecondaryClass}
                      >
                        发测试消息
                      </button>
                      <button
                        type="button"
                        onClick={() => setEditing(editing?.id === channel.id ? null : channel)}
                        className={buttonGhostClass}
                      >
                        管理映射
                      </button>
                      <button
                        type="button"
                        onClick={() => disconnect(channel)}
                        disabled={busy}
                        className="text-[12px] font-semibold text-danger hover:underline disabled:opacity-50"
                      >
                        断开
                      </button>
                    </div>
                  ) : null}
                  {editing?.id === channel.id ? (
                    <ChannelMappingForm
                      channel={channel}
                      issues={issues.data?.issues ?? []}
                      agents={agents.data?.agents ?? []}
                      busy={busy}
                      onSave={(patch) => update(channel, patch)}
                      onCancel={() => setEditing(null)}
                    />
                  ) : null}
                </div>
              ))}
            </div>
          )}
        </Card>

        <Card>
          <CardHead title="Telegram / Lark" meta="后续" actions={<Pill tone="muted">未连接</Pill>} />
          <p className="mt-2 text-[13px] leading-relaxed text-ink-muted">
            当前版本只启用 Slack。Telegram 与 Lark 的签名校验和线程映射接口已经预留，渠道页会在 provider 上线后自动增加连接入口。
          </p>
          <div className="mt-4 rounded-[12px] border border-dashed border-line p-4 text-[13px] text-ink-muted">
            需要的权限：读取频道消息、发送线程回复、读取工作区成员。
          </div>
        </Card>
      </div>
    </div>
  );
}

function ChannelMappingForm({
  channel,
  issues,
  agents,
  busy,
  onSave,
  onCancel,
}: {
  channel: ChannelConnection;
  issues: { id: string; title: string }[];
  agents: { id: string; name: string }[];
  busy: boolean;
  onSave: (patch: Record<string, unknown>) => void;
  onCancel: () => void;
}) {
  const [issueId, setIssueId] = useState(channel.default_issue_id ?? "");
  const [agentId, setAgentId] = useState(channel.default_agent_id ?? "");
  const [enabled, setEnabled] = useState(channel.enabled);
  return (
    <div className="mt-3 rounded-[10px] bg-paper-raised p-3">
      <div className="grid gap-3 sm:grid-cols-2">
        <label className="block text-[12px] font-semibold">
          默认任务
          <select value={issueId} onChange={(event) => setIssueId(event.target.value)} className={inputClass}>
            <option value="">不指定</option>
            {issues.map((issue) => (
              <option key={issue.id} value={issue.id}>
                {issue.title}
              </option>
            ))}
          </select>
        </label>
        <label className="block text-[12px] font-semibold">
          默认智能体
          <select value={agentId} onChange={(event) => setAgentId(event.target.value)} className={inputClass}>
            <option value="">不指定</option>
            {agents.map((agent) => (
              <option key={agent.id} value={agent.id}>
                {agent.name}
              </option>
            ))}
          </select>
        </label>
      </div>
      <label className="mt-3 flex items-center gap-2 text-[12px] font-semibold">
        <input type="checkbox" checked={enabled} onChange={(event) => setEnabled(event.target.checked)} />
        启用这个频道
      </label>
      <div className="mt-3 flex gap-2">
        <button
          type="button"
          onClick={() =>
            onSave({
              default_issue_id: issueId,
              default_agent_id: agentId,
              enabled,
            })
          }
          disabled={busy}
          className={buttonPrimaryClass}
        >
          保存映射
        </button>
        <button type="button" onClick={onCancel} className={buttonGhostClass}>
          取消
        </button>
      </div>
    </div>
  );
}
