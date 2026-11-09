"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useParams } from "next/navigation";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { Agent, CreateRuntimeResponse, Runtime } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { useAgents, useRuntimes } from "@/lib/hooks/workspace-data";
import { CreateRuntimeDialog } from "@/components/runtimes/create-runtime-dialog";
import { RotatedTokenDialog } from "@/components/runtimes/rotated-token-dialog";
import { buttonPrimaryClass, FormError } from "@/components/ui/form";
import { formatDateTime } from "@/lib/issues";

function boundAgentsLabel(runtime: Runtime, agents: Agent[]): string {
  const bound = agents.filter((agent) => agent.runtime_id === runtime.id);
  if (bound.length === 0) {
    return `${runtime.agent_count} 台`;
  }
  const names = bound
    .slice(0, 3)
    .map((agent) => (agent.enabled ? agent.name : `${agent.name}（已停用）`))
    .join("、");
  return bound.length > 3 ? `${names} 等 ${bound.length} 台` : names;
}

export default function RuntimesPage() {
  const params = useParams<{ workspace: string }>();
  const slug = params.workspace;
  const me = useMe();
  const runtimes = useRuntimes(slug);
  const agents = useAgents(slug);
  const queryClient = useQueryClient();
  const membership = me.data?.memberships.find(
    (item) => item.workspace_slug === slug,
  );
  const canManage =
    membership?.role === "owner" || membership?.role === "admin";

  const [dialogOpen, setDialogOpen] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [confirmRevoke, setConfirmRevoke] = useState<string | null>(null);
  const [confirmRotate, setConfirmRotate] = useState<string | null>(null);
  const [busyId, setBusyId] = useState<string | null>(null);
  const [rotated, setRotated] = useState<{
    runtimeName: string;
    token: string;
  } | null>(null);

  async function revoke(runtime: Runtime) {
    setBusyId(runtime.id);
    setError(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/runtimes/${encodeURIComponent(runtime.id)}/revoke`,
        { method: "POST" },
      );
      await queryClient.invalidateQueries({ queryKey: ["runtimes", slug] });
      await queryClient.invalidateQueries({ queryKey: ["issues", slug] });
      setConfirmRevoke(null);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "出了点问题，请重试。");
    } finally {
      setBusyId(null);
    }
  }

  async function setDefault(runtime: Runtime) {
    setBusyId(runtime.id);
    setError(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/runtimes/${encodeURIComponent(runtime.id)}/default`,
        { method: "POST" },
      );
      await queryClient.invalidateQueries({ queryKey: ["runtimes", slug] });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "设置默认运行时失败。");
    } finally {
      setBusyId(null);
    }
  }

  async function rotate(runtime: Runtime) {
    setBusyId(runtime.id);
    setError(null);
    try {
      const response = await apiFetch<CreateRuntimeResponse>(
        `/api/workspaces/${encodeURIComponent(slug)}/runtimes/${encodeURIComponent(runtime.id)}/rotate`,
        { method: "POST" },
      );
      setRotated({ runtimeName: runtime.name, token: response.token });
      setConfirmRotate(null);
      await queryClient.invalidateQueries({ queryKey: ["runtimes", slug] });
      await queryClient.invalidateQueries({ queryKey: ["issues", slug] });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "轮换失败，请重试。");
    } finally {
      setBusyId(null);
    }
  }

  return (
    <div className="hp-rise">
      <div className="flex flex-wrap items-end justify-between gap-7">
        <div>
          <h1 className="max-w-[900px] overflow-hidden font-display text-[clamp(36px,4vw,52px)] font-medium leading-[1.08] tracking-[-0.045em]">
            <span className="hp-title-reveal">运行时</span>
          </h1>
          <p className="mt-3.5 max-w-[650px] text-base leading-[1.65] text-ink-muted">
            运行时是本机执行 Agent 的进程。token 只显示前缀，轮换后旧 token
            立即失效；离线机器不会领取新任务。开始执行任务时优先使用默认运行时。
          </p>
        </div>
        {canManage ? (
          <button
            type="button"
            className={buttonPrimaryClass}
            onClick={() => setDialogOpen(true)}
          >
            接入运行时
          </button>
        ) : null}
      </div>

      {error ? <FormError>{error}</FormError> : null}

      <section className="mt-7">
        {runtimes.isPending ? (
          <div className="grid gap-4 md:grid-cols-2" aria-busy="true">
            <div className="h-36 animate-pulse rounded-lg bg-line/40" />
            <div className="h-36 animate-pulse rounded-lg bg-line/40" />
          </div>
        ) : runtimes.isError ? (
          <div className="rounded-lg border border-line bg-paper-raised p-6">
            <p className="text-ink-muted">运行时列表加载失败。</p>
            <button
              type="button"
              onClick={() => runtimes.refetch()}
              className="mt-3 rounded-md border border-line bg-paper px-3 py-2 text-sm font-medium hover:border-potato"
            >
              重试
            </button>
          </div>
        ) : runtimes.data.runtimes.length === 0 ? (
          <div className="rounded-lg border border-dashed border-line p-8 text-center">
            <h2 className="font-display text-xl font-semibold">
              还没有运行时。
            </h2>
            <p className="mx-auto mt-2 max-w-lg text-sm leading-relaxed text-ink-muted">
              创建运行时并复制 token，在本机启动 daemon。daemon
              上线后，绑定它的智能体才能领取任务。
            </p>
            {canManage ? (
              <button
                type="button"
                className={`${buttonPrimaryClass} mt-5`}
                onClick={() => setDialogOpen(true)}
              >
                接入第一台运行时
              </button>
            ) : null}
          </div>
        ) : (
          <ul className="grid gap-4 md:grid-cols-2">
            {runtimes.data.runtimes.map((runtime) => (
              <li
                key={runtime.id}
                className="rounded-[20px] bg-paper-raised p-5"
              >
                <div className="flex items-start justify-between gap-3">
                  <div>
                    <div className="flex flex-wrap items-center gap-2">
                      <p className="font-display text-lg font-semibold">
                        {runtime.name}
                      </p>
                      {runtime.is_default ? (
                        <span className="rounded-full bg-success-soft px-2.5 py-1 text-[11px] font-semibold text-leaf">
                          默认
                        </span>
                      ) : null}
                    </div>
                    <p className="mt-1 font-mono text-[10px] uppercase tracking-wider text-ink-muted">
                      {runtime.version || "未上报版本"}
                    </p>
                  </div>
                  <span
                    className={
                      runtime.online
                        ? "rounded-full bg-leaf/15 px-2.5 py-1 font-mono text-[10px] uppercase tracking-wider text-leaf"
                        : "rounded-full border border-line px-2.5 py-1 font-mono text-[10px] uppercase tracking-wider text-ink-muted"
                    }
                  >
                    {runtime.online ? "在线" : "离线"}
                  </span>
                </div>
                <dl className="mt-4 grid grid-cols-2 gap-2 text-sm">
                  <div>
                    <dt className="text-xs text-ink-muted">绑定智能体</dt>
                    <dd>
                      {boundAgentsLabel(runtime, agents.data?.agents ?? [])}
                    </dd>
                  </div>
                  <div>
                    <dt className="text-xs text-ink-muted">最后心跳</dt>
                    <dd>{formatDateTime(runtime.last_seen_at)}</dd>
                  </div>
                  <div>
                    <dt className="text-xs text-ink-muted">令牌前缀</dt>
                    <dd className="font-mono text-xs">
                      {runtime.token_prefix || "—"}
                    </dd>
                  </div>
                  <div>
                    <dt className="text-xs text-ink-muted">上次轮换</dt>
                    <dd>{formatDateTime(runtime.last_rotated_at)}</dd>
                  </div>
                </dl>
                <div className="mt-3 flex flex-wrap gap-1.5 text-[11px]">
                  <span className="rounded-full bg-paper-deep px-2.5 py-1 font-medium text-ink-muted">
                    sandbox ·{" "}
                    {runtime.sandbox_kind === "container"
                      ? runtime.sandbox_ref || "container"
                      : "宿主直接执行"}
                  </span>
                  <span
                    className={
                      runtime.capabilities?.git
                        ? "rounded-full bg-success-soft px-2.5 py-1 font-medium text-leaf"
                        : "rounded-full bg-paper-deep px-2.5 py-1 text-ink-muted"
                    }
                  >
                    git {runtime.capabilities?.git ? "已声明" : "未声明"}
                  </span>
                  <span
                    className={
                      runtime.capabilities?.worktree
                        ? "rounded-full bg-success-soft px-2.5 py-1 font-medium text-leaf"
                        : "rounded-full bg-paper-deep px-2.5 py-1 text-ink-muted"
                    }
                  >
                    worktree{" "}
                    {runtime.capabilities?.worktree ? "已声明" : "未声明"}
                  </span>
                </div>
                {canManage ? (
                  <div className="mt-4 flex flex-wrap items-center gap-3">
                    {runtime.is_default ? (
                      <span className="text-[13px] font-medium text-ink-muted">
                        当前默认
                      </span>
                    ) : (
                      <button
                        type="button"
                        onClick={() => setDefault(runtime)}
                        disabled={busyId === runtime.id}
                        className="text-sm font-medium text-ink-muted underline decoration-line underline-offset-4 hover:text-ink disabled:opacity-60"
                      >
                        设为默认
                      </button>
                    )}
                    {confirmRotate === runtime.id ? (
                      <>
                        <button
                          type="button"
                          onClick={() => rotate(runtime)}
                          disabled={busyId === runtime.id}
                          className="rounded-md bg-ember px-3 py-2 text-sm font-medium text-paper-raised disabled:opacity-60"
                        >
                          确认轮换
                        </button>
                        <button
                          type="button"
                          onClick={() => setConfirmRotate(null)}
                          className="text-sm text-ink-muted underline decoration-line underline-offset-4 hover:text-ink"
                        >
                          取消
                        </button>
                      </>
                    ) : (
                      <button
                        type="button"
                        onClick={() => setConfirmRotate(runtime.id)}
                        className="text-sm font-medium text-ink-muted underline decoration-line underline-offset-4 hover:text-ink"
                      >
                        轮换令牌
                      </button>
                    )}
                    {confirmRevoke === runtime.id ? (
                      <>
                        <button
                          type="button"
                          onClick={() => revoke(runtime)}
                          disabled={busyId === runtime.id}
                          className="rounded-md bg-danger px-3 py-2 text-sm font-medium text-paper-raised disabled:opacity-60"
                        >
                          确认撤销
                        </button>
                        <button
                          type="button"
                          onClick={() => setConfirmRevoke(null)}
                          className="text-sm text-ink-muted underline decoration-line underline-offset-4 hover:text-ink"
                        >
                          取消
                        </button>
                      </>
                    ) : (
                      <button
                        type="button"
                        onClick={() => setConfirmRevoke(runtime.id)}
                        className="text-sm font-medium text-ink-muted underline decoration-line underline-offset-4 hover:text-danger"
                      >
                        撤销运行时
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
        <CreateRuntimeDialog
          slug={slug}
          open={dialogOpen}
          onClose={() => setDialogOpen(false)}
        />
      ) : null}

      <RotatedTokenDialog
        runtimeName={rotated?.runtimeName ?? ""}
        token={rotated?.token ?? ""}
        open={rotated !== null}
        onClose={() => setRotated(null)}
      />
    </div>
  );
}
