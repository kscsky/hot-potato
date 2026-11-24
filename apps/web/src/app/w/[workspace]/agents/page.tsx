"use client";

import { useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useParams } from "next/navigation";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { Agent } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { useAgents, useMembers, useRuntimes } from "@/lib/hooks/workspace-data";
import { CreateAgentDialog } from "@/components/agents/create-agent-dialog";
import { AgentSkills } from "@/components/agents/agent-skills";
import { HolderAvatar } from "@/components/ui/holder-avatar";
import { DangerConfirmDialog } from "@/components/ui/danger-confirm-dialog";
import {
  buttonPrimaryClass,
  FormError,
  inputClass,
} from "@/components/ui/form";

function agentState(agent: Agent) {
  if (!agent.enabled) {
    return { label: "已停用", className: "bg-paper-deep text-ink-muted" };
  }
  if (agent.execution_mode === "runtime") {
    return agent.runtime_online
      ? { label: "在线", className: "bg-success-soft text-leaf" }
      : { label: "离线", className: "bg-danger-soft text-danger" };
  }
  return { label: "演示", className: "bg-warning-soft text-[#865814]" };
}

export default function AgentsPage() {
  const params = useParams<{ workspace: string }>();
  const slug = params.workspace;
  const me = useMe();
  const agents = useAgents(slug);
  const members = useMembers(slug);
  const runtimes = useRuntimes(slug);
  const queryClient = useQueryClient();
  const membership = me.data?.memberships.find(
    (item) => item.workspace_slug === slug,
  );
  const canManage =
    membership?.role === "owner" || membership?.role === "admin";

  const [dialogOpen, setDialogOpen] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [confirmDelete, setConfirmDelete] = useState<string | null>(null);
  const [busyId, setBusyId] = useState<string | null>(null);
  const [defaultSelection, setDefaultSelection] = useState("");
  const [defaultSaving, setDefaultSaving] = useState(false);
  const [defaultNotice, setDefaultNotice] = useState<string | null>(null);

  const runtimeList = runtimes.data?.runtimes ?? [];
  const defaultRuntime = runtimeList.find((runtime) => runtime.is_default);
  const selectedDefault = defaultSelection || defaultRuntime?.id || "";

  const memberNames = new Map(
    (members.data?.members ?? []).map((member) => [
      member.user_id,
      member.display_name,
    ]),
  );
  const deleteFor =
    (agents.data?.agents ?? []).find((agent) => agent.id === confirmDelete) ??
    null;

  async function toggle(agent: Agent) {
    setBusyId(agent.id);
    setError(null);
    try {
      await apiFetch<Agent>(
        `/api/workspaces/${encodeURIComponent(slug)}/agents/${encodeURIComponent(agent.id)}`,
        { method: "PATCH", body: { enabled: !agent.enabled } },
      );
      await queryClient.invalidateQueries({ queryKey: ["agents", slug] });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "出了点问题，请重试。");
    } finally {
      setBusyId(null);
    }
  }

  async function remove(agent: Agent) {
    setBusyId(agent.id);
    setError(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/agents/${encodeURIComponent(agent.id)}`,
        { method: "DELETE" },
      );
      await queryClient.invalidateQueries({ queryKey: ["agents", slug] });
      setConfirmDelete(null);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "出了点问题，请重试。");
    } finally {
      setBusyId(null);
    }
  }

  async function saveDefault() {
    if (!selectedDefault) return;
    setDefaultSaving(true);
    setError(null);
    setDefaultNotice(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/runtimes/${encodeURIComponent(selectedDefault)}/default`,
        { method: "POST" },
      );
      await queryClient.invalidateQueries({ queryKey: ["runtimes", slug] });
      setDefaultSelection("");
      setDefaultNotice("默认运行时已更新。");
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "保存默认运行时失败。");
    }
    setDefaultSaving(false);
  }

  return (
    <div className="hp-rise">
      <div className="flex flex-wrap items-end justify-between gap-7">
        <div>
          <h1 className="max-w-[900px] overflow-hidden font-display text-[clamp(36px,4vw,52px)] font-medium leading-[1.08] tracking-[-0.045em]">
            <span className="hp-title-reveal">智能体名册。</span>
          </h1>
          <p className="mt-3.5 max-w-[650px] text-base leading-[1.65] text-ink-muted">
            每台智能体由谁借出、在哪个运行时上、绑了什么技能，一眼看到。
          </p>
        </div>
        {canManage ? (
          <button
            type="button"
            className={buttonPrimaryClass}
            onClick={() => setDialogOpen(true)}
          >
            新建智能体
          </button>
        ) : null}
      </div>

      {error && !confirmDelete ? <FormError>{error}</FormError> : null}

      <section
        aria-label="默认运行时配置"
        className="mt-5 rounded-[18px] bg-paper-raised p-5"
      >
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 className="text-base font-semibold">默认运行时</h2>
          <span className="font-mono text-[10px] font-semibold uppercase tracking-[0.14em] text-ink-muted">
            DEFAULT
          </span>
        </div>
        <p className="mt-2.5 max-w-[720px] text-sm leading-relaxed text-ink-muted">
          新建任务指派给智能体时，run
          优先在默认运行时上创建。默认运行时离线时会提示你重新选择，不会静默换到别的机器。
        </p>
        <div className="mt-4 max-w-[520px]">
          <label
            htmlFor="default-runtime"
            className="block text-sm font-medium"
          >
            默认运行时
          </label>
          <select
            id="default-runtime"
            value={selectedDefault}
            onChange={(event) => setDefaultSelection(event.target.value)}
            disabled={!canManage || runtimes.isPending}
            className={inputClass}
          >
            <option value="">未设置 · 每次开始任务前手动选择</option>
            {runtimeList.map((runtime) => (
              <option
                key={runtime.id}
                value={runtime.id}
                disabled={!runtime.online}
              >
                {runtime.name}
                {runtime.online ? " · 在线" : " · 离线"}
                {runtime.is_default ? " · 当前默认" : ""}
              </option>
            ))}
          </select>
          <p className="mt-1.5 text-[13px] text-ink-muted">
            离线运行时不可选；可在「运行时」页查看每台机器的能力。
          </p>
        </div>
        <div className="mt-3 flex flex-wrap items-center gap-3">
          <button
            type="button"
            onClick={saveDefault}
            disabled={
              !canManage ||
              !selectedDefault ||
              defaultSaving ||
              !runtimeList.find(
                (runtime) => runtime.id === selectedDefault && runtime.online,
              )
            }
            className={buttonPrimaryClass}
          >
            {defaultSaving ? "正在保存…" : "保存默认"}
          </button>
          <Link
            href={`/w/${slug}/runtimes`}
            className="text-[13px] font-semibold text-ink-muted underline decoration-line underline-offset-4 hover:text-ink"
          >
            管理运行时
          </Link>
        </div>
        {defaultNotice ? (
          <div
            role="status"
            className="mt-3 rounded-[10px] bg-success-soft px-3 py-2.5 text-sm text-leaf"
          >
            {defaultNotice}
          </div>
        ) : null}
      </section>

      <section className="mt-7">
        {agents.isPending ? (
          <div
            className="grid gap-4 md:grid-cols-2 xl:grid-cols-3"
            aria-busy="true"
          >
            {[0, 1, 2].map((index) => (
              <div
                key={index}
                className="h-48 animate-pulse rounded-[20px] bg-paper-raised"
              />
            ))}
          </div>
        ) : agents.isError ? (
          <div className="rounded-[20px] bg-paper-raised p-6">
            <p className="text-ink-muted">智能体名册加载失败。</p>
            <button
              type="button"
              onClick={() => agents.refetch()}
              className="mt-3 rounded-[10px] bg-paper-deep px-3.5 py-2 text-sm font-semibold hover:bg-line"
            >
              重试
            </button>
          </div>
        ) : agents.data.agents.length === 0 ? (
          <div className="flex flex-col items-center rounded-[24px] bg-paper-raised px-6 py-16 text-center">
            <span className="inline-flex h-16 w-16 items-center justify-center rounded-[20px] bg-teal-soft text-ember-strong">
              <svg
                aria-hidden="true"
                viewBox="0 0 24 24"
                className="h-6 w-6"
                fill="none"
                stroke="currentColor"
                strokeWidth="1.8"
                strokeLinecap="round"
                strokeLinejoin="round"
              >
                <path d="M9 10a3 3 0 0 1 5.9 1.7l-.8 1.6M17 20h-1M12 14l-2 2m0 0-2-2m2 2v-6" />
                <path d="M10 11a4 4 0 0 1 4-4h1a4 4 0 0 1 4 4v1a4 4 0 0 1-4 4h-1a4 4 0 0 1-4-4v-1" />
              </svg>
            </span>
            <h2 className="mt-5 font-display text-2xl font-medium tracking-[-0.03em]">
              还没有智能体。
            </h2>
            <p className="mt-2 max-w-[470px] text-base leading-[1.65] text-ink-muted">
              先注册一台智能体，并把它借给小队成员，路线模板里的智能体步骤才能执行。
            </p>
            {canManage ? (
              <button
                type="button"
                className={`${buttonPrimaryClass} mt-6`}
                onClick={() => setDialogOpen(true)}
              >
                新建第一个智能体
              </button>
            ) : null}
          </div>
        ) : (
          <ul className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
            {agents.data.agents.map((agent) => {
              const state = agentState(agent);
              return (
                <li
                  key={agent.id}
                  className="flex flex-col rounded-[20px] bg-paper-raised p-5"
                >
                  <div className="flex items-start justify-between gap-3">
                    <div className="flex items-center gap-3">
                      <HolderAvatar
                        kind="agent"
                        label={agent.name}
                        color={agent.color}
                        size="lg"
                      />
                      <div>
                        <p className="text-lg font-semibold leading-tight tracking-[-0.02em]">
                          {agent.name}
                        </p>
                        <p className="mt-0.5 text-[13px] text-ink-muted">
                          归属{" "}
                          {agent.owner_user_id
                            ? (memberNames.get(agent.owner_user_id) ??
                              "未知成员")
                            : "未指定"}
                        </p>
                      </div>
                    </div>
                    <span
                      className={`rounded-full px-2.5 py-1 text-[11px] font-semibold ${state.className}`}
                    >
                      {state.label}
                    </span>
                  </div>

                  <p className="mt-3 min-h-[2.5rem] line-clamp-2 text-[13px] leading-[1.6] text-ink-muted">
                    {agent.instructions || "还没有填写职责说明。"}
                  </p>

                  <div className="mt-3 flex flex-wrap items-center gap-2 text-[12px] text-ink-muted">
                    <span className="inline-flex items-center gap-1.5">
                      <span
                        className={`h-[7px] w-[7px] rounded-full ${
                          agent.execution_mode === "runtime"
                            ? agent.runtime_online
                              ? "bg-[#55ad88]"
                              : "bg-[#e47a71]"
                            : "bg-butter"
                        }`}
                      />
                      {agent.execution_mode === "runtime"
                        ? `${agent.runtime_name || "未命名运行时"} · ${
                            agent.runtime_online ? "在线" : "离线"
                          }${
                            defaultRuntime?.id === agent.runtime_id
                              ? " · 默认"
                              : ""
                          }`
                        : "演示模式，不执行真实 CLI"}
                    </span>
                    <span>被 {agent.usage_count} 条路线使用</span>
                  </div>

                  <AgentSkills
                    slug={slug}
                    agentId={agent.id}
                    canManage={canManage}
                  />

                  <div className="mt-auto flex flex-wrap items-center gap-3 pt-5 text-[13px]">
                    <Link
                      href={`/w/${slug}/agents/${agent.id}`}
                      className="font-semibold text-ink hover:text-ember-strong"
                    >
                      编辑
                    </Link>
                    {canManage ? (
                      <>
                        <button
                          type="button"
                          onClick={() => toggle(agent)}
                          disabled={busyId === agent.id}
                          className="font-semibold text-ink hover:text-ember-strong disabled:opacity-60"
                        >
                          {agent.enabled ? "停用" : "启用"}
                        </button>
                        <button
                          type="button"
                          onClick={() => {
                            setError(null);
                            setConfirmDelete(agent.id);
                          }}
                          className="text-danger hover:underline"
                        >
                          删除
                        </button>
                      </>
                    ) : null}
                  </div>
                </li>
              );
            })}
          </ul>
        )}
      </section>

      {deleteFor ? (
        <DangerConfirmDialog
          open
          icon="agent"
          title={`删除智能体 ${deleteFor.name}？`}
          description="这不只是移除一张卡片：进行中的工作和路线承接都会受影响。"
          targetTitle={`${deleteFor.name} · ${deleteFor.adapter_id}`}
          targetMeta={`被 ${deleteFor.usage_count} 条路线使用 · ${deleteFor.runtime_name || "未指定运行时"}`}
          impacts={[
            "智能体停用并从可用列表移除，不再接收新任务。",
            "当前进行中的回合会停止，并标记为智能体已删除。",
            `引用它的 ${deleteFor.usage_count} 条路线需要重新指派承接智能体。`,
          ]}
          retained={[
            "历史运行、交接、日志和交付物。",
            "已创建的任务与路线本身。",
          ]}
          alternative={
            <>
              <strong className="font-semibold text-ink">只是暂时不用？</strong>
              取消后选择「停用」，避免删除配置；进行中的回合同样会停止。
            </>
          }
          acknowledgeLabel={`我了解：删除会影响 ${deleteFor.usage_count} 条路线，并停止当前进行中的回合。`}
          footnote="勾选后才能删除"
          confirmLabel="删除智能体"
          pending={busyId === deleteFor.id}
          error={error}
          onCancel={() => {
            setConfirmDelete(null);
            setError(null);
          }}
          onConfirm={() => void remove(deleteFor)}
        />
      ) : null}

      {canManage ? (
        <CreateAgentDialog
          slug={slug}
          open={dialogOpen}
          onClose={() => setDialogOpen(false)}
        />
      ) : null}
    </div>
  );
}
