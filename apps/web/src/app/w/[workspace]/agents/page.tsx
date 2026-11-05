"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useParams } from "next/navigation";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { Agent } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { useAgents } from "@/lib/hooks/workspace-data";
import { CreateAgentDialog } from "@/components/agents/create-agent-dialog";
import { AgentSkills } from "@/components/agents/agent-skills";
import { HolderAvatar } from "@/components/ui/holder-avatar";
import { buttonPrimaryClass, FormError } from "@/components/ui/form";

export default function AgentsPage() {
  const params = useParams<{ workspace: string }>();
  const slug = params.workspace;
  const me = useMe();
  const agents = useAgents(slug);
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

  return (
    <div>
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <p className="font-mono text-[11px] uppercase tracking-[0.16em] text-potato">
            工作区
          </p>
          <h1 className="mt-2 font-display text-3xl font-semibold tracking-tight">
            智能体名册。
          </h1>
          <p className="mt-2 max-w-2xl leading-relaxed text-ink-muted">
            智能体负责路线中的回合。停用的智能体不能再接新活；正在等它的回合会停在原地，并说明准确原因。
          </p>
        </div>
        {canManage ? (
          <button
            type="button"
            className={buttonPrimaryClass}
            onClick={() => setDialogOpen(true)}
          >
            添加智能体
          </button>
        ) : null}
      </div>

      {error ? <FormError>{error}</FormError> : null}

      <section className="mt-7">
        {agents.isPending ? (
          <div
            className="grid gap-4 md:grid-cols-2 xl:grid-cols-3"
            aria-busy="true"
          >
            {[0, 1, 2].map((index) => (
              <div
                key={index}
                className="h-48 animate-pulse rounded-lg bg-line/40"
              />
            ))}
          </div>
        ) : agents.isError ? (
          <div className="rounded-lg border border-line bg-paper-raised p-6">
            <p className="text-ink-muted">智能体名册加载失败。</p>
            <button
              type="button"
              onClick={() => agents.refetch()}
              className="mt-3 rounded-md border border-line bg-paper px-3 py-2 text-sm font-medium hover:border-potato"
            >
              重试
            </button>
          </div>
        ) : agents.data.agents.length === 0 ? (
          <div className="rounded-lg border border-dashed border-line p-8 text-center">
            <h2 className="font-display text-xl font-semibold">
              还没有智能体。
            </h2>
            <p className="mx-auto mt-2 max-w-md text-sm leading-relaxed text-ink-muted">
              添加一个智能体，路线里才会有智能体回合。之后可以停用或删除它，不会抹掉历史。
            </p>
            {canManage ? (
              <button
                type="button"
                className={`${buttonPrimaryClass} mt-5`}
                onClick={() => setDialogOpen(true)}
              >
                添加第一个智能体
              </button>
            ) : null}
          </div>
        ) : (
          <ul className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
            {agents.data.agents.map((agent) => (
              <li
                key={agent.id}
                className="flex flex-col rounded-lg border border-line bg-paper-raised p-5"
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
                      <p className="font-display text-lg font-semibold leading-tight">
                        {agent.name}
                      </p>
                      <p className="font-mono text-[10px] uppercase tracking-wider text-ink-muted">
                        智能体 · {agent.initials}
                      </p>
                    </div>
                  </div>
                  <span
                    className={
                      agent.enabled
                        ? "rounded-full bg-leaf/15 px-2.5 py-1 font-mono text-[10px] uppercase tracking-wider text-leaf"
                        : "rounded-full border border-line px-2.5 py-1 font-mono text-[10px] uppercase tracking-wider text-ink-muted"
                    }
                  >
                    {agent.enabled ? "已启用" : "已停用"}
                  </span>
                </div>

                <p className="mt-3 min-h-[2.5rem] line-clamp-2 text-sm leading-relaxed text-ink-muted">
                  {agent.instructions || "还没有填写职责说明。"}
                </p>

                <div className="mt-3 flex flex-wrap items-center gap-2 text-xs">
                  <span className="rounded-full border border-line px-2 py-0.5 font-mono text-[10px] uppercase tracking-wider text-ink-muted">
                    {agent.execution_mode === "runtime" ? "Runtime" : "Mock"}
                  </span>
                  {agent.execution_mode === "runtime" ? (
                    <span
                      className={
                        agent.runtime_online ? "text-leaf" : "text-danger"
                      }
                    >
                      {agent.runtime_name || "未命名运行时"} ·{" "}
                      {agent.runtime_online ? "在线" : "离线"}
                    </span>
                  ) : (
                    <span className="text-ink-muted">
                      仅演示，不执行真实 CLI
                    </span>
                  )}
                </div>

                <p className="mt-3 font-mono text-[10px] uppercase tracking-wider text-ink-muted">
                  被 {agent.usage_count} 条路线使用
                </p>

                <AgentSkills
                  slug={slug}
                  agentId={agent.id}
                  canManage={canManage}
                />

                {canManage ? (
                  <div className="mt-auto flex flex-wrap items-center gap-2 pt-4">
                    <button
                      type="button"
                      onClick={() => toggle(agent)}
                      disabled={busyId === agent.id}
                      className="rounded-md border border-line bg-paper px-3 py-2 text-sm font-medium hover:border-potato disabled:opacity-60"
                    >
                      {agent.enabled ? "停用" : "启用"}
                    </button>
                    {confirmDelete === agent.id ? (
                      <>
                        <button
                          type="button"
                          onClick={() => remove(agent)}
                          disabled={busyId === agent.id}
                          className="rounded-md bg-danger px-3 py-2 text-sm font-medium text-paper-raised hover:opacity-90 disabled:opacity-60"
                        >
                          确认删除
                        </button>
                        <button
                          type="button"
                          onClick={() => setConfirmDelete(null)}
                          className="text-sm text-ink-muted underline decoration-line underline-offset-4 hover:text-ink"
                        >
                          取消
                        </button>
                      </>
                    ) : (
                      <button
                        type="button"
                        onClick={() => setConfirmDelete(agent.id)}
                        className="text-sm font-medium text-ink-muted underline decoration-line underline-offset-4 hover:text-danger"
                      >
                        删除
                      </button>
                    )}
                  </div>
                ) : null}
              </li>
            ))}
          </ul>
        )}
      </section>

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
