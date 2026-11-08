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
  provider: "slack" | "telegram" | "lark";
  teamId: string;
  channelId: string;
  issueId: string;
  agentId: string;
  botToken: string;
  signingSecret: string;
  appId: string;
  appSecret: string;
  verificationToken: string;
  encryptKey: string;
};

const emptyDraft: ChannelDraft = {
  provider: "slack",
  teamId: "",
  channelId: "",
  issueId: "",
  agentId: "",
  botToken: "",
  signingSecret: "",
  appId: "",
  appSecret: "",
  verificationToken: "",
  encryptKey: "",
};

const providerLabels: Record<string, string> = {
  slack: "Slack",
  telegram: "Telegram",
  lark: "Lark",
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
      await apiFetch(`/api/workspaces/${encodeURIComponent(slug)}/channels`, {
        method: "POST",
        body: {
          provider: draft.provider,
          external_team_id: draft.teamId,
          external_channel_id: draft.channelId,
          default_issue_id: draft.issueId,
          default_agent_id: draft.agentId,
          bot_token: draft.botToken,
          signing_secret: draft.signingSecret,
          app_id: draft.appId,
          app_secret: draft.appSecret,
          verification_token: draft.verificationToken,
          encrypt_key: draft.encryptKey,
        },
      });
      setConnectOpen(false);
      setDraft(emptyDraft);
      await queryClient.invalidateQueries({ queryKey: ["channels", slug] });
      setNotice(
        draft.provider === "telegram"
          ? "Telegram 已连接。API 会自动开始 long polling，不需要公网回调。"
          : draft.provider === "lark"
            ? "Lark 已连接。把事件订阅地址指向 /api/channels/lark/events。"
            : "Slack 已连接。把事件回调地址填到 Slack App 后即可接收消息。",
      );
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
      setNotice(
        `测试消息已送达 ${providerLabels[channel.provider] ?? channel.provider}。`,
      );
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "测试消息发送失败。");
    } finally {
      setBusy(false);
    }
  }

  async function disconnect(channel: ChannelConnection) {
    if (
      !window.confirm(`断开 ${channel.external_channel_id}？之后不再接收消息。`)
    ) {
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
        <PageHeader
          title="消息从哪儿进来。"
          subtitle="加载完成前不显示半截列表。"
        />
        <LoadingBlock rows={3} label="正在加载，不会闪烁或显示半截内容。" />
      </div>
    );
  }

  const channelList = channels.data?.channels ?? [];
  const mapped = Boolean(draft.issueId && draft.agentId);
  const canConnect =
    mapped &&
    (draft.provider === "telegram"
      ? Boolean(draft.botToken.trim())
      : draft.provider === "slack"
        ? Boolean(
            draft.teamId.trim() &&
            draft.channelId.trim() &&
            draft.botToken.trim() &&
            draft.signingSecret.trim(),
          )
        : Boolean(
            draft.teamId.trim() &&
            draft.channelId.trim() &&
            draft.appId.trim() &&
            draft.appSecret.trim() &&
            draft.verificationToken.trim(),
          ));

  return (
    <div className="hp-rise">
      <PageHeader
        title="消息从哪儿进来。"
        subtitle="把 Slack、Telegram 或 Lark 接到工作区；外部消息会变成一次可控的智能体调用，回复回到原线程。"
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
          <CardHead
            title={`连接 ${providerLabels[draft.provider]}`}
            meta={draft.provider.toUpperCase()}
          />
          <p className="mt-2 text-[13px] leading-relaxed text-ink-muted">
            {draft.provider === "telegram"
              ? "保存后 API 会用数据库租约自动 long polling，不需要公网回调；Bot Token 服务端加密保存。"
              : draft.provider === "lark"
                ? "使用事件订阅；把回调地址指向 /api/channels/lark/events。凭据服务端加密保存。"
                : "需要 Slack App 的 Bot Token 与 Signing Secret。凭据服务端加密保存，不会回显。"}
          </p>
          <div className="mt-4 grid gap-4 sm:grid-cols-2">
            <label className="block text-[13px] font-semibold sm:col-span-2">
              渠道类型
              <select
                value={draft.provider}
                onChange={(event) =>
                  setDraft({
                    ...emptyDraft,
                    issueId: draft.issueId,
                    agentId: draft.agentId,
                    provider: event.target.value as ChannelDraft["provider"],
                  })
                }
                className={inputClass}
              >
                <option value="slack">Slack</option>
                <option value="telegram">Telegram</option>
                <option value="lark">Lark</option>
              </select>
            </label>
            <label className="block text-[13px] font-semibold">
              {draft.provider === "lark" ? "Tenant key" : "Team ID"}
              <input
                value={draft.teamId}
                onChange={(event) =>
                  setDraft({ ...draft, teamId: event.target.value })
                }
                placeholder={
                  draft.provider === "lark"
                    ? "tenant_key"
                    : draft.provider === "telegram"
                      ? "可留空，自动读取 Bot 用户名"
                      : "T012345"
                }
                className={inputClass}
              />
            </label>
            <label className="block text-[13px] font-semibold">
              {draft.provider === "lark"
                ? "Chat ID"
                : draft.provider === "telegram"
                  ? "指定 Chat ID（可选）"
                  : "Channel ID"}
              <input
                value={draft.channelId}
                onChange={(event) =>
                  setDraft({ ...draft, channelId: event.target.value })
                }
                placeholder={
                  draft.provider === "telegram" ? "留空接收所有会话" : "C012345"
                }
                className={inputClass}
              />
            </label>
            <label className="block text-[13px] font-semibold">
              默认任务
              <select
                value={draft.issueId}
                onChange={(event) =>
                  setDraft({ ...draft, issueId: event.target.value })
                }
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
                onChange={(event) =>
                  setDraft({ ...draft, agentId: event.target.value })
                }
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
            {draft.provider === "lark" ? (
              <>
                <label className="block text-[13px] font-semibold">
                  App ID
                  <input
                    value={draft.appId}
                    onChange={(event) =>
                      setDraft({ ...draft, appId: event.target.value })
                    }
                    className={inputClass}
                  />
                </label>
                <label className="block text-[13px] font-semibold">
                  App Secret
                  <input
                    type="password"
                    value={draft.appSecret}
                    onChange={(event) =>
                      setDraft({ ...draft, appSecret: event.target.value })
                    }
                    className={inputClass}
                  />
                </label>
                <label className="block text-[13px] font-semibold">
                  Verification Token
                  <input
                    type="password"
                    value={draft.verificationToken}
                    onChange={(event) =>
                      setDraft({
                        ...draft,
                        verificationToken: event.target.value,
                      })
                    }
                    className={inputClass}
                  />
                </label>
                <label className="block text-[13px] font-semibold">
                  Encrypt Key（可选）
                  <input
                    type="password"
                    value={draft.encryptKey}
                    onChange={(event) =>
                      setDraft({ ...draft, encryptKey: event.target.value })
                    }
                    className={inputClass}
                  />
                </label>
              </>
            ) : (
              <>
                <label className="block text-[13px] font-semibold">
                  Bot Token
                  <input
                    type="password"
                    value={draft.botToken}
                    onChange={(event) =>
                      setDraft({ ...draft, botToken: event.target.value })
                    }
                    placeholder={
                      draft.provider === "telegram" ? "123456:ABC…" : "xoxb-…"
                    }
                    className={inputClass}
                  />
                </label>
                {draft.provider === "slack" ? (
                  <label className="block text-[13px] font-semibold">
                    Signing Secret
                    <input
                      type="password"
                      value={draft.signingSecret}
                      onChange={(event) =>
                        setDraft({
                          ...draft,
                          signingSecret: event.target.value,
                        })
                      }
                      className={inputClass}
                    />
                  </label>
                ) : null}
              </>
            )}
          </div>
          <div className="mt-4 flex gap-2.5">
            <button
              type="button"
              onClick={connect}
              disabled={busy || !canConnect}
              className={buttonPrimaryClass}
            >
              {busy ? "连接中…" : "保存连接"}
            </button>
            <button
              type="button"
              onClick={() => setConnectOpen(false)}
              className={buttonGhostClass}
            >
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
          <CardHead
            title="已接入渠道"
            meta="CHANNELS"
            actions={<Pill tone="ok">v1</Pill>}
          />
          <p className="mt-2 text-[13px] leading-relaxed text-ink-muted">
            频道里的消息会进入默认任务，Agent 的回复会回到原线程或原会话。
          </p>
          {channelList.length === 0 ? (
            <div className="mt-4 rounded-[12px] bg-paper p-4 text-sm text-ink-muted">
              还没有连接任何渠道。
            </div>
          ) : (
            <div className="mt-3 space-y-2">
              {channelList.map((channel) => (
                <div key={channel.id} className="rounded-[12px] bg-paper p-3.5">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <strong className="text-[14px]">
                      {providerLabels[channel.provider] ?? channel.provider}
                      {" · "}
                      {channel.external_channel_id || "全部会话"}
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
                    Team {channel.external_team_id} · 创建于{" "}
                    {formatDateTime(channel.created_at)}
                  </p>
                  <p className="mt-1.5 text-[12px] text-ink-muted">
                    默认任务：
                    {issueTitles.get(channel.default_issue_id ?? "") ??
                      "未指定"}{" "}
                    · 默认智能体：
                    {agentNames.get(channel.default_agent_id ?? "") ?? "未指定"}
                  </p>
                  {channel.last_error ? (
                    <p className="mt-1.5 text-[12px] text-danger">
                      {channel.last_error}
                    </p>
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
                        onClick={() =>
                          setEditing(
                            editing?.id === channel.id ? null : channel,
                          )
                        }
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
          <CardHead
            title="接入说明"
            meta="PROVIDERS"
            actions={<Pill tone="ok">Slack / Telegram / Lark</Pill>}
          />
          <p className="mt-2 text-[13px] leading-relaxed text-ink-muted">
            Telegram 使用 long polling，API 重启后按数据库 offset
            继续，不会重复消费同一批消息；多实例通过连接租约互斥。
          </p>
          <p className="mt-2 text-[13px] leading-relaxed text-ink-muted">
            Lark 使用事件订阅，回调地址为{" "}
            <code className="font-mono text-[12px]">
              /api/channels/lark/events
            </code>
            ，支持 verification token 与 Encrypt Key 签名。
          </p>
          <div className="mt-4 rounded-[12px] border border-dashed border-line p-4 text-[13px] text-ink-muted">
            默认任务与默认智能体必须同时配置，否则消息只记录连接错误，不会创建调用。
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
          <select
            value={issueId}
            onChange={(event) => setIssueId(event.target.value)}
            className={inputClass}
          >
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
          <select
            value={agentId}
            onChange={(event) => setAgentId(event.target.value)}
            className={inputClass}
          >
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
        <input
          type="checkbox"
          checked={enabled}
          onChange={(event) => setEnabled(event.target.checked)}
        />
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
