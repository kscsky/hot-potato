"use client";

import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { Agent, AgentColor, Skill } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { useAgent, useMembers, useRuntimes } from "@/lib/hooks/workspace-data";
import { useAgentSkills, useSkills } from "@/lib/hooks/platform";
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
    { value: "potato", label: "土豆", className: "bg-[#d9a066]" },
    { value: "ember", label: "余烬", className: "bg-ember" },
    { value: "butter", label: "奶油", className: "bg-butter" },
    { value: "leaf", label: "苔绿", className: "bg-leaf" },
    { value: "ink", label: "墨青", className: "bg-slate" },
  ];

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

  const [name, setName] = useState(agent.name);
  const [owner, setOwner] = useState(agent.owner_user_id ?? "");
  const [instructions, setInstructions] = useState(agent.instructions);
  const [color, setColor] = useState<AgentColor>(agent.color);
  const [runtimeId, setRuntimeId] = useState(agent.runtime_id ?? "");
  const [adapterId, setAdapterId] = useState<string>(
    agent.adapter_id ?? "claude",
  );
  const [skillIds, setSkillIds] = useState<string[] | null>(null);
  const [saved, setSaved] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);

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

  const skillList = skills.data?.skills ?? [];
  const boundIds =
    skillIds ?? boundSkills.data?.skills.map((skill) => skill.id) ?? [];
  const memberNames = new Map(
    (members.data?.members ?? []).map((member) => [
      member.user_id,
      member.display_name,
    ]),
  );

  function toggleSkill(id: string) {
    setSkillIds(
      boundIds.includes(id)
        ? boundIds.filter((value) => value !== id)
        : [...boundIds, id],
    );
  }

  async function save() {
    setBusy(true);
    setError(null);
    setFieldErrors({});
    setSaved(false);
    try {
      await apiFetch<Agent>(
        `/api/workspaces/${encodeURIComponent(slug)}/agents/${encodeURIComponent(agent.id)}`,
        {
          method: "PATCH",
          body: {
            name,
            owner_user_id: owner || undefined,
            instructions,
            color,
            runtime_id: runtimeId,
            adapter_id: adapterId,
          },
        },
      );
      if (skillIds) {
        await apiFetch(
          `/api/workspaces/${encodeURIComponent(slug)}/agents/${encodeURIComponent(agent.id)}/skills`,
          { method: "PUT", body: { skill_ids: skillIds } },
        );
      }
      await queryClient.invalidateQueries({
        queryKey: ["agent", slug, agent.id],
      });
      await queryClient.invalidateQueries({ queryKey: ["agents", slug] });
      await queryClient.invalidateQueries({
        queryKey: ["agent-skills", slug, agent.id],
      });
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

  async function toggleEnabled() {
    setBusy(true);
    setError(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/agents/${encodeURIComponent(agent.id)}`,
        { method: "PATCH", body: { enabled: !agent.enabled } },
      );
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
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/agents/${encodeURIComponent(agent.id)}`,
        { method: "DELETE" },
      );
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
          subtitle="改名称、归属和运行时；适配器只能选运行时本机声明可用的。"
          actions={
            <>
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
          下一次派发会立即使用新的归属、运行时和适配器。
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
            </dl>
          </Card>

          {canManage ? (
            <Card>
              <CardHead title="危险操作" />
              <p className="mt-2 text-[13px] leading-relaxed text-ink-muted">
                停用后不再领取新任务，进行中的回合会跑完。删除会一并移除技能绑定。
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
                  {adapterId} · {runtimeId ? "绑定运行时" : "未绑定"}
                </p>
              </div>
            </div>
          </Card>
        </aside>
      </div>
    </div>
  );
}
