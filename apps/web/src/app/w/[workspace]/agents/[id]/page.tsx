"use client";

import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { Agent, AgentColor, MCPServer, Skill } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import {
  useAgent,
  useAgentActivity,
  useMembers,
  useRuntimes,
} from "@/lib/hooks/workspace-data";
import {
  useAgentSkills,
  useMCPServers,
  useSkills,
  useWorkspace,
} from "@/lib/hooks/platform";
import { formatDateTime, roleLabel } from "@/lib/issues";
import {
  buttonDangerClass,
  buttonGhostClass,
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
  inputClass,
} from "@/components/ui/form";
import { HolderAvatar } from "@/components/ui/holder-avatar";
import {
  Card,
  CardHead,
  ErrorState,
  LoadingBlock,
  PageHeader,
  PermissionNotice,
  Pill,
} from "@/components/ui/platform";

const colorChoices: { value: AgentColor; label: string; className: string }[] =
  [
    { value: "potato", label: "暖棕", className: "bg-[#d9a066]" },
    { value: "ember", label: "余烬", className: "bg-ember" },
    { value: "butter", label: "奶油", className: "bg-butter" },
    { value: "leaf", label: "苔绿", className: "bg-leaf" },
    { value: "ink", label: "墨青", className: "bg-slate" },
  ];

const runStatusLabels: Record<string, string> = {
  queued: "排队中",
  running: "运行中",
  succeeded: "已完成",
  failed: "失败",
  cancelled: "已取消",
};

// 与 daemon 注入的 .hotpotato-mcp.json 格式一致；密钥只显示 key 名。
function buildMCPPreview(servers: MCPServer[], selectedIds: string[]): string {
  const entries: Record<string, unknown> = {};
  for (const server of servers) {
    if (!selectedIds.includes(server.id)) continue;
    if (server.transport === "stdio") {
      const parts = server.command.trim().split(/\s+/).filter(Boolean);
      const entry: Record<string, unknown> = { command: parts[0] ?? "" };
      if (parts.length > 1) entry.args = parts.slice(1);
      if (server.env_keys.length > 0) {
        entry.env = Object.fromEntries(
          server.env_keys.map((key) => [key, "••••"]),
        );
      }
      entries[server.name] = entry;
    } else {
      const entry: Record<string, unknown> = { type: "sse", url: server.url };
      if (server.header_keys.length > 0) {
        entry.headers = Object.fromEntries(
          server.header_keys.map((key) => [key, "••••"]),
        );
      }
      entries[server.name] = entry;
    }
  }
  return JSON.stringify({ mcpServers: entries }, null, 2);
}

export default function AgentEditPage() {
  const params = useParams<{ workspace: string; id: string }>();
  const slug = params.workspace;
  const agentId = params.id;
  const me = useMe();
  const agent = useAgent(slug, agentId);
  const membership = me.data?.memberships.find(
    (item) => item.workspace_slug === slug,
  );
  const canManage =
    membership?.role === "owner" || membership?.role === "admin";

  if (agent.isPending) {
    return (
      <div>
        <PageHeader
          title="正在读取智能体。"
          subtitle="加载完成前不显示半截表单。"
        />
        <LoadingBlock rows={3} label="正在加载，不会闪烁或显示半截内容。" />
      </div>
    );
  }
  if (agent.isError) {
    return (
      <div>
        <PageHeader title="智能体暂时没接上。" />
        <ErrorState error={agent.error} onRetry={() => agent.refetch()} />
      </div>
    );
  }

  return (
    <AgentEditForm
      key={agent.data.id}
      slug={slug}
      agent={agent.data}
      canManage={canManage}
    />
  );
}

function AgentEditForm({
  slug,
  agent,
  canManage,
}: {
  slug: string;
  agent: Agent;
  canManage: boolean;
}) {
  const router = useRouter();
  const queryClient = useQueryClient();
  const members = useMembers(slug);
  const runtimes = useRuntimes(slug);
  const skills = useSkills(slug);
  const boundSkills = useAgentSkills(slug, agent.id);
  const mcpServers = useMCPServers(slug);
  const workspace = useWorkspace(slug);
  const activity = useAgentActivity(slug, agent.id);

  const [name, setName] = useState(agent.name);
  const [owner, setOwner] = useState(agent.owner_user_id ?? "");
  const [instructions, setInstructions] = useState(agent.instructions);
  const [color, setColor] = useState<AgentColor>(agent.color);
  const [runtimeId, setRuntimeId] = useState(agent.runtime_id ?? "");
  const [adapterId, setAdapterId] = useState<string>(
    agent.adapter_id ?? "claude",
  );
  const [model, setModel] = useState(agent.model ?? "");
  const [timeoutMinutes, setTimeoutMinutes] = useState<string>(
    agent.turn_timeout_minutes > 0 ? String(agent.turn_timeout_minutes) : "",
  );
  const [maxConcurrency, setMaxConcurrency] = useState<string>(
    agent.max_concurrency > 0 ? String(agent.max_concurrency) : "",
  );
  const [mentionEnabled, setMentionEnabled] = useState(agent.mention_enabled);
  const [skillIds, setSkillIds] = useState<string[] | null>(null);
  const [mcpIds, setMcpIds] = useState<string[] | null>(null);
  const [defaultBusy, setDefaultBusy] = useState(false);
  const [saved, setSaved] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);

  function workspaceApi(suffix: string) {
    return `/api/workspaces/${encodeURIComponent(slug)}${suffix}`;
  }

  const selectedRuntime = runtimes.data?.runtimes.find(
    (item) => item.id === runtimeId,
  );
  const runtimeAdapters =
    selectedRuntime?.adapters && selectedRuntime.adapters.length > 0
      ? selectedRuntime.adapters
      : selectedRuntime
        ? ["claude"]
        : [];
  const adapterChoices = runtimeId
    ? Array.from(new Set([...runtimeAdapters, agent.adapter_id ?? "claude"]))
    : ["claude", "codex", "gemini"];
  const capabilityTags = Object.entries(selectedRuntime?.capabilities ?? {})
    .filter(([, enabled]) => enabled)
    .map(([key]) => key);

  const skillList = skills.data?.skills ?? [];
  const boundIds =
    skillIds ?? boundSkills.data?.skills.map((skill) => skill.id) ?? [];
  const memberNames = new Map(
    (members.data?.members ?? []).map((member) => [
      member.user_id,
      member.display_name,
    ]),
  );

  const serverList = mcpServers.data?.servers ?? [];
  const boundMcpIds =
    mcpIds ??
    serverList
      .filter((server) =>
        (server.agents ?? []).some((binding) => binding.agent_id === agent.id),
      )
      .map((server) => server.id);

  const isDefaultAgent =
    workspace.data?.default_agent_id != null &&
    workspace.data.default_agent_id === agent.id;

  const activityRuns = activity.data?.runs ?? [];
  const finished =
    (activity.data?.succeeded ?? 0) + (activity.data?.failed ?? 0);
  const successRate =
    finished > 0
      ? Math.round(((activity.data?.succeeded ?? 0) / finished) * 100)
      : null;

  function toggleSkill(id: string) {
    setSkillIds(
      boundIds.includes(id)
        ? boundIds.filter((value) => value !== id)
        : [...boundIds, id],
    );
  }

  function toggleMcp(id: string) {
    setMcpIds(
      boundMcpIds.includes(id)
        ? boundMcpIds.filter((value) => value !== id)
        : [...boundMcpIds, id],
    );
  }

  async function save() {
    setBusy(true);
    setError(null);
    setFieldErrors({});
    setSaved(false);
    try {
      await apiFetch<Agent>(
        workspaceApi(`/agents/${encodeURIComponent(agent.id)}`),
        {
          method: "PATCH",
          body: {
            name,
            owner_user_id: owner || undefined,
            instructions,
            color,
            runtime_id: runtimeId,
            adapter_id: adapterId,
            model: model.trim(),
            turn_timeout_minutes:
              timeoutMinutes.trim() === "" ? 0 : Number(timeoutMinutes),
            max_concurrency:
              maxConcurrency.trim() === "" ? 0 : Number(maxConcurrency),
            mention_enabled: mentionEnabled,
          },
        },
      );
      if (skillIds) {
        await apiFetch(
          workspaceApi(`/agents/${encodeURIComponent(agent.id)}/skills`),
          { method: "PUT", body: { skill_ids: skillIds } },
        );
      }
      if (mcpIds) {
        for (const server of serverList) {
          const current = (server.agents ?? []).map(
            (binding) => binding.agent_id,
          );
          const shouldBind = mcpIds.includes(server.id);
          const isBound = current.includes(agent.id);
          if (shouldBind === isBound) continue;
          const next = shouldBind
            ? [...current, agent.id]
            : current.filter((id) => id !== agent.id);
          await apiFetch(
            workspaceApi(
              `/mcp-servers/${encodeURIComponent(server.id)}/agents`,
            ),
            { method: "PUT", body: { agent_ids: next } },
          );
        }
      }
      await queryClient.invalidateQueries({
        queryKey: ["agent", slug, agent.id],
      });
      await queryClient.invalidateQueries({ queryKey: ["agents", slug] });
      await queryClient.invalidateQueries({
        queryKey: ["agent-skills", slug, agent.id],
      });
      await queryClient.invalidateQueries({ queryKey: ["mcp-servers", slug] });
      setSaved(true);
    } catch (err) {
      if (err instanceof ApiError) {
        setError(err.message);
        setFieldErrors(err.fields);
      } else {
        setError("保存失败，请重试。");
      }
    } finally {
      setBusy(false);
    }
  }

  async function toggleDefault() {
    setDefaultBusy(true);
    setError(null);
    try {
      await apiFetch(
        workspaceApi(`/agents/${encodeURIComponent(agent.id)}/default`),
        { method: "POST", body: { default: !isDefaultAgent } },
      );
      await queryClient.invalidateQueries({ queryKey: ["workspace", slug] });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "操作失败，请重试。");
    } finally {
      setDefaultBusy(false);
    }
  }

  async function toggleEnabled() {
    setBusy(true);
    setError(null);
    try {
      await apiFetch(workspaceApi(`/agents/${encodeURIComponent(agent.id)}`), {
        method: "PATCH",
        body: { enabled: !agent.enabled },
      });
      await queryClient.invalidateQueries({
        queryKey: ["agent", slug, agent.id],
      });
      await queryClient.invalidateQueries({ queryKey: ["agents", slug] });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "操作失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  async function remove() {
    setBusy(true);
    setError(null);
    try {
      await apiFetch(workspaceApi(`/agents/${encodeURIComponent(agent.id)}`), {
        method: "DELETE",
      });
      await queryClient.invalidateQueries({ queryKey: ["agents", slug] });
      router.push(`/w/${slug}/agents`);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "删除失败，请重试。");
      setBusy(false);
    }
  }

  return (
    <div className="hp-rise">
      <Link
        href={`/w/${slug}/agents`}
        className="text-[13px] font-semibold text-ink-muted hover:text-ink"
      >
        ← 智能体名册
      </Link>
      <div className="mt-3.5">
        <PageHeader
          title={`${name || agent.name}。`}
          subtitle="改名称、归属和运行时；绑定技能与 MCP 服务器；设为默认智能体。"
          actions={
            <>
              {isDefaultAgent ? <Pill tone="ok">默认承接人</Pill> : null}
              <Pill tone={agent.enabled ? "ok" : "muted"}>
                {agent.enabled ? "已启用" : "已停用"}
              </Pill>
              {canManage ? (
                <button
                  type="button"
                  className={buttonSecondaryClass}
                  onClick={toggleEnabled}
                  disabled={busy}
                >
                  {agent.enabled ? "停用" : "启用"}
                </button>
              ) : null}
            </>
          }
        />
      </div>

      {saved ? (
        <div className="mt-5 rounded-[12px] bg-success-soft px-4 py-3 text-sm text-leaf">
          <strong>已保存。</strong>{" "}
          下一次派发会立即使用新的归属、运行时、适配器和 MCP 绑定。
        </div>
      ) : null}
      {error ? <FormError>{error}</FormError> : null}
      {!canManage ? (
        <PermissionNotice>
          这个区域对你只读。智能体的编辑、停用和删除需要所有者或管理员；你可以查看配置与技能绑定。
        </PermissionNotice>
      ) : null}

      <div className="mt-5 grid gap-4 lg:grid-cols-[minmax(0,1fr)_320px]">
        <div className="space-y-4">
          <Card>
            <CardHead title="基本" meta="PROFILE" />
            <div className="mt-4 grid gap-4 sm:grid-cols-2">
              <label className="block text-[13px] font-semibold">
                名称
                <input
                  value={name}
                  onChange={(event) => setName(event.target.value)}
                  readOnly={!canManage}
                  className={inputClass}
                />
                {fieldErrors.name ? (
                  <span className="mt-1 block text-xs text-danger">
                    {fieldErrors.name}
                  </span>
                ) : null}
              </label>
              <label className="block text-[13px] font-semibold">
                归属成员
                <select
                  value={owner}
                  onChange={(event) => setOwner(event.target.value)}
                  disabled={!canManage}
                  className={inputClass}
                >
                  <option value="">未指定</option>
                  {(members.data?.members ?? []).map((member) => (
                    <option key={member.user_id} value={member.user_id}>
                      {member.display_name} · {roleLabel(member.role)}
                    </option>
                  ))}
                </select>
                <span className="mt-1 block text-[12px] font-normal text-ink-muted">
                  借出者负责它的运行费用与行为。
                </span>
              </label>
              <label className="block text-[13px] font-semibold sm:col-span-2">
                说明
                <textarea
                  value={instructions}
                  onChange={(event) => setInstructions(event.target.value)}
                  readOnly={!canManage}
                  rows={3}
                  className={inputClass}
                />
              </label>
              <div className="sm:col-span-2">
                <p className="text-[13px] font-semibold">颜色</p>
                <div
                  className="mt-2 flex flex-wrap gap-2"
                  role="radiogroup"
                  aria-label="智能体颜色"
                >
                  {colorChoices.map((choice) => (
                    <button
                      key={choice.value}
                      type="button"
                      role="radio"
                      aria-checked={color === choice.value}
                      disabled={!canManage}
                      onClick={() => setColor(choice.value)}
                      className={`inline-flex items-center gap-2 rounded-full border px-3 py-1.5 text-xs font-semibold ${
                        color === choice.value
                          ? "border-ember bg-teal-soft text-ember-strong"
                          : "border-line text-ink-muted"
                      }`}
                    >
                      <span
                        className={`h-3 w-3 rounded-full ${choice.className}`}
                      />
                      {choice.label}
                    </button>
                  ))}
                </div>
              </div>
            </div>
          </Card>

          <Card>
            <CardHead title="运行环境" meta="RUNTIME" />
            <div className="mt-4 grid gap-4 sm:grid-cols-2">
              <label className="block text-[13px] font-semibold">
                运行时
                <select
                  value={runtimeId}
                  onChange={(event) => {
                    setRuntimeId(event.target.value);
                    setAdapterId("claude");
                  }}
                  disabled={!canManage}
                  className={inputClass}
                >
                  <option value="">不绑定</option>
                  {(runtimes.data?.runtimes ?? []).map((runtime) => (
                    <option key={runtime.id} value={runtime.id}>
                      {runtime.name} · {runtime.online ? "在线" : "离线"}
                    </option>
                  ))}
                </select>
                <span className="mt-1 block text-[12px] font-normal text-ink-muted">
                  离线运行时不会领取新任务。
                </span>
              </label>
              <label className="block text-[13px] font-semibold">
                适配器
                <select
                  value={adapterId}
                  onChange={(event) => setAdapterId(event.target.value)}
                  disabled={!canManage}
                  className={inputClass}
                >
                  {adapterChoices.map((adapter) => (
                    <option key={adapter} value={adapter}>
                      {adapter}
                    </option>
                  ))}
                </select>
                <span className="mt-1 block text-[12px] font-normal text-ink-muted">
                  只列出当前运行时声明可用的适配器。
                </span>
              </label>
              {selectedRuntime ? (
                <div className="sm:col-span-2">
                  <p className="text-[13px] font-semibold">运行时能力</p>
                  <div className="mt-2 flex flex-wrap gap-1.5">
                    {capabilityTags.length === 0 ? (
                      <span className="rounded-full bg-paper-deep px-2.5 py-1 text-[11px] font-medium text-ink-muted">
                        未上报能力
                      </span>
                    ) : (
                      capabilityTags.map((capability) => (
                        <span
                          key={capability}
                          className="rounded-full bg-teal-soft px-2.5 py-1 font-mono text-[11px] font-medium text-ember-strong"
                        >
                          {capability}
                        </span>
                      ))
                    )}
                  </div>
                  <p className="mt-1 text-[12px] text-ink-muted">
                    该运行时在线并已上报的能力；MCP 注入需要运行时支持
                    <span className="mx-1 font-mono text-[11px]">mcp</span>。
                  </p>
                </div>
              ) : null}
            </div>
          </Card>

          <Card>
            <CardHead title="运行参数" meta="PARAMS" />
            <div className="mt-4 grid gap-4 sm:grid-cols-2">
              <label className="block text-[13px] font-semibold">
                默认模型
                <input
                  value={model}
                  onChange={(event) => setModel(event.target.value)}
                  readOnly={!canManage}
                  placeholder="留空跟随 CLI 默认"
                  className={`${inputClass} font-mono`}
                />
                <span className="mt-1 block text-[12px] font-normal text-ink-muted">
                  例如 claude-sonnet-4-5；仅支持该参数的适配器生效。
                </span>
                {fieldErrors.model ? (
                  <span className="mt-1 block text-xs text-danger">
                    {fieldErrors.model}
                  </span>
                ) : null}
              </label>
              <label className="block text-[13px] font-semibold">
                单回合超时（分钟）
                <input
                  value={timeoutMinutes}
                  onChange={(event) => setTimeoutMinutes(event.target.value)}
                  readOnly={!canManage}
                  type="number"
                  min={0}
                  max={240}
                  placeholder="0 = 跟随运行时默认"
                  className={inputClass}
                />
                <span className="mt-1 block text-[12px] font-normal text-ink-muted">
                  0 表示使用 daemon 默认（30 分钟）；最长 240。
                </span>
                {fieldErrors.turn_timeout_minutes ? (
                  <span className="mt-1 block text-xs text-danger">
                    {fieldErrors.turn_timeout_minutes}
                  </span>
                ) : null}
              </label>
              <label className="block text-[13px] font-semibold">
                最大并发
                <input
                  value={maxConcurrency}
                  onChange={(event) => setMaxConcurrency(event.target.value)}
                  readOnly={!canManage}
                  type="number"
                  min={0}
                  max={10}
                  placeholder="0 = 跟随工作区配额"
                  className={inputClass}
                />
                <span className="mt-1 block text-[12px] font-normal text-ink-muted">
                  这个智能体最多同时执行几个任务（含预检）；0
                  表示跟随工作区配额，最大 10。
                </span>
                {fieldErrors.max_concurrency ? (
                  <span className="mt-1 block text-xs text-danger">
                    {fieldErrors.max_concurrency}
                  </span>
                ) : null}
              </label>
            </div>
          </Card>

          <Card>
            <CardHead title="技能绑定" meta="SKILLS" />
            <div className="mt-3 space-y-1">
              {skillList.length === 0 ? (
                <p className="text-sm text-ink-muted">这个工作区还没有技能。</p>
              ) : (
                skillList.map((skill: Skill) => (
                  <label
                    key={skill.id}
                    className="flex cursor-pointer items-start gap-3 rounded-[10px] px-2 py-2.5 text-sm hover:bg-paper-deep/50"
                  >
                    <input
                      type="checkbox"
                      checked={boundIds.includes(skill.id)}
                      onChange={() => toggleSkill(skill.id)}
                      disabled={!canManage}
                      className="mt-1"
                    />
                    <span>
                      <strong>{skill.name}</strong>
                      <span className="mt-0.5 block text-[12px] text-ink-muted">
                        {skill.description || "没有说明。"}
                      </span>
                    </span>
                  </label>
                ))
              )}
            </div>
          </Card>

          <Card>
            <CardHead title="MCP 服务器" meta="MCP" />
            <p className="mt-2 text-[12px] leading-relaxed text-ink-muted">
              勾选后，该智能体运行时会注入对应 MCP
              配置。仅探测成功且已启用的服务器可绑定。
            </p>
            <div className="mt-3 space-y-2">
              {serverList.length === 0 ? (
                <p className="text-sm text-ink-muted">
                  工作区还没有 MCP 服务器，先到
                  <Link
                    href={`/w/${slug}/mcp`}
                    className="mx-1 font-semibold text-ink hover:underline"
                  >
                    MCP 管理
                  </Link>
                  添加。
                </p>
              ) : (
                serverList.map((server) => {
                  const usable = server.enabled && server.status === "ok";
                  return (
                    <label
                      key={server.id}
                      className={`flex items-start gap-3 rounded-[12px] border border-line bg-paper px-3 py-2.5 ${
                        usable ? "cursor-pointer" : "opacity-60"
                      }`}
                    >
                      <input
                        type="checkbox"
                        checked={boundMcpIds.includes(server.id)}
                        onChange={() => toggleMcp(server.id)}
                        disabled={!canManage || !usable}
                        className="mt-1"
                      />
                      <span className="min-w-0 flex-1">
                        <strong className="block text-[13px]">
                          {server.name}
                        </strong>
                        <span className="block truncate font-mono text-[12px] text-ink-muted">
                          {server.transport === "stdio"
                            ? server.command
                            : server.url}
                          {server.tools.length > 0
                            ? ` · ${server.tools.length} tools`
                            : ""}
                        </span>
                      </span>
                      <span
                        className={`rounded-full px-2 py-0.5 text-[11px] font-semibold ${
                          usable
                            ? "bg-teal-soft text-ember-strong"
                            : server.enabled
                              ? "bg-danger-soft text-danger"
                              : "bg-paper-deep text-ink-muted"
                        }`}
                      >
                        {server.enabled ? server.status : "已停用"}
                      </span>
                    </label>
                  );
                })
              )}
            </div>
            {boundMcpIds.length > 0 ? (
              <div className="mt-3">
                <p className="text-[13px] font-semibold">
                  生效配置预览（密钥不显示值）
                </p>
                <pre className="mt-2 max-h-60 overflow-auto rounded-[12px] bg-slate px-4 py-3 font-mono text-[12px] leading-relaxed text-white/90">
                  {buildMCPPreview(serverList, boundMcpIds)}
                </pre>
              </div>
            ) : null}
          </Card>

          <Card>
            <CardHead title="默认设置" meta="DEFAULTS" />
            <div className="mt-3 space-y-2">
              <label
                className={`flex items-start gap-3 rounded-[10px] px-2 py-2.5 text-sm ${
                  canManage ? "cursor-pointer hover:bg-paper-deep/50" : ""
                }`}
              >
                <input
                  type="checkbox"
                  checked={isDefaultAgent}
                  onChange={toggleDefault}
                  disabled={!canManage || defaultBusy}
                  className="mt-1"
                />
                <span>
                  <strong>设为新建任务默认承接人</strong>
                  <span className="mt-0.5 block text-[12px] text-ink-muted">
                    新建任务未指定承接人时，第一棒自动预填此智能体。
                  </span>
                </span>
              </label>
              <label
                className={`flex items-start gap-3 rounded-[10px] px-2 py-2.5 text-sm ${
                  canManage ? "cursor-pointer hover:bg-paper-deep/50" : ""
                }`}
              >
                <input
                  type="checkbox"
                  checked={mentionEnabled}
                  onChange={(event) => setMentionEnabled(event.target.checked)}
                  disabled={!canManage}
                  className="mt-1"
                />
                <span>
                  <strong>允许 @Agent 触发</strong>
                  <span className="mt-0.5 block text-[12px] text-ink-muted">
                    评论 @{name || agent.name} 时自动创建旁路调用；关闭后 @
                    它不会有反应。
                  </span>
                </span>
              </label>
            </div>
            {canManage ? (
              <div className="mt-4 flex flex-wrap gap-2.5">
                <button
                  type="button"
                  onClick={save}
                  disabled={busy}
                  className={buttonPrimaryClass}
                >
                  {busy ? "保存中…" : "保存修改"}
                </button>
                <Link href={`/w/${slug}/agents`} className={buttonGhostClass}>
                  取消
                </Link>
              </div>
            ) : null}
          </Card>
        </div>

        <aside className="space-y-4">
          <Card>
            <CardHead title="状态" />
            <dl className="mt-3 space-y-2.5 text-[13px]">
              <div className="flex items-center justify-between gap-3">
                <dt className="text-ink-muted">状态</dt>
                <dd className="font-semibold">
                  {agent.enabled ? "已启用" : "已停用"} ·{" "}
                  {agent.execution_mode === "runtime"
                    ? agent.runtime_online
                      ? "在线"
                      : "离线"
                    : "演示"}
                </dd>
              </div>
              <div className="flex items-center justify-between gap-3">
                <dt className="text-ink-muted">归属</dt>
                <dd className="font-semibold">
                  {memberNames.get(agent.owner_user_id ?? "") ?? "未指定"}
                </dd>
              </div>
              <div className="flex items-center justify-between gap-3">
                <dt className="text-ink-muted">创建于</dt>
                <dd>{formatDateTime(agent.created_at)}</dd>
              </div>
              <div className="flex items-center justify-between gap-3">
                <dt className="text-ink-muted">累计回合</dt>
                <dd>{agent.usage_count}</dd>
              </div>
              <div className="flex items-center justify-between gap-3">
                <dt className="text-ink-muted">成功率</dt>
                <dd className="font-semibold">
                  {successRate === null ? "暂无完结回合" : `${successRate}%`}
                </dd>
              </div>
            </dl>
          </Card>

          <Card>
            <CardHead title="最近活动" meta="RUNS" />
            <div className="mt-2">
              {activity.isPending ? (
                <p className="py-2 text-[12px] text-ink-muted">加载中…</p>
              ) : activityRuns.length === 0 ? (
                <p className="py-2 text-[12px] text-ink-muted">
                  还没有运行记录。
                </p>
              ) : (
                activityRuns.map((run) => (
                  <Link
                    key={run.id}
                    href={`/w/${slug}/issues/${run.issue_id}`}
                    className="flex items-start gap-3 border-b border-line py-2.5 last:border-b-0 hover:bg-paper-deep/40"
                  >
                    <HolderAvatar
                      kind="agent"
                      label={name || agent.name}
                      color={color}
                      size="sm"
                    />
                    <span className="min-w-0">
                      <strong className="block truncate text-[13px]">
                        {run.issue_title}
                      </strong>
                      <span className="block text-[12px] text-ink-muted">
                        {formatDateTime(run.created_at)} ·{" "}
                        {runStatusLabels[run.status] ?? run.status}
                      </span>
                    </span>
                  </Link>
                ))
              )}
            </div>
          </Card>

          {canManage ? (
            <Card>
              <CardHead title="危险操作" />
              <p className="mt-2 text-[13px] leading-relaxed text-ink-muted">
                停用后不再领取新任务，进行中的回合会跑完。删除会一并移除技能与
                MCP 绑定。
              </p>
              <div className="mt-3 flex flex-wrap gap-2">
                <button
                  type="button"
                  onClick={toggleEnabled}
                  disabled={busy}
                  className={buttonSecondaryClass}
                >
                  {agent.enabled ? "停用智能体" : "启用智能体"}
                </button>
                {confirmDelete ? (
                  <button
                    type="button"
                    onClick={remove}
                    disabled={busy}
                    className={buttonDangerClass}
                  >
                    确认删除
                  </button>
                ) : (
                  <button
                    type="button"
                    onClick={() => setConfirmDelete(true)}
                    className={buttonDangerClass}
                  >
                    删除
                  </button>
                )}
              </div>
            </Card>
          ) : null}

          <Card>
            <CardHead title="预览" />
            <div className="mt-3 flex items-center gap-3">
              <HolderAvatar
                kind="agent"
                label={name || agent.name}
                color={color}
                size="lg"
              />
              <div>
                <p className="font-semibold">{name || agent.name}</p>
                <p className="text-[12px] text-ink-muted">
                  {adapterId}
                  {model.trim() ? ` · ${model.trim()}` : ""} ·{" "}
                  {runtimeId ? "绑定运行时" : "未绑定"}
                </p>
              </div>
            </div>
          </Card>
        </aside>
      </div>
    </div>
  );
}
