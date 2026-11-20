"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { Run, RunEvent } from "@/lib/api/types";
import { useRunEvents } from "@/lib/hooks/workspace-data";
import { buttonPrimaryClass, FormError } from "@/components/ui/form";
import { formatDateTime } from "@/lib/issues";

const statusLabels: Record<string, string> = {
  queued: "正在启动",
  running: "运行中",
  succeeded: "已成功",
  failed: "失败",
  cancelled: "已取消",
};

type StructuredLog = {
  type: string;
  title: string;
  detail?: string;
  duration_ms?: number;
  exit_code?: number;
  input_tokens?: number;
  output_tokens?: number;
  cache_read_tokens?: number;
  cost_usd?: number;
  tool_calls?: number;
};

const logTags: Record<
  string,
  { label: string; color: string; background: string }
> = {
  lifecycle: {
    label: "启动",
    color: "#9eb2b8",
    background: "rgba(255,255,255,0.06)",
  },
  think: { label: "思考", color: "#9eb2b8", background: "transparent" },
  tool: {
    label: "工具",
    color: "#9ec7ee",
    background: "rgba(91,141,184,0.18)",
  },
  knowledge: {
    label: "检索",
    color: "#c8b3e8",
    background: "rgba(146,111,199,0.2)",
  },
  bash: {
    label: "命令",
    color: "#83ceb0",
    background: "rgba(64,145,108,0.2)",
  },
  heartbeat: {
    label: "心跳",
    color: "#edc77f",
    background: "rgba(201,162,75,0.16)",
  },
  file: {
    label: "文件",
    color: "#8fd0c2",
    background: "rgba(79,170,152,0.16)",
  },
  error: {
    label: "失败",
    color: "#ee9a92",
    background: "rgba(182,72,67,0.22)",
  },
  done: {
    label: "完成",
    color: "#83ceb0",
    background: "rgba(64,145,108,0.2)",
  },
};

function structuredLog(event: RunEvent): StructuredLog | null {
  const payload = event.payload as StructuredLog | undefined;
  if (!payload || typeof payload !== "object") return null;
  if (typeof payload.type !== "string" || typeof payload.title !== "string") {
    return null;
  }
  return payload;
}

function formatClock(value: string): string {
  return new Date(value).toLocaleTimeString("zh-CN", {
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
    hour12: false,
  });
}

function formatDuration(ms: number): string {
  if (!Number.isFinite(ms) || ms <= 0) return "—";
  if (ms < 1000) return `${(ms / 1000).toFixed(1)}s`;
  if (ms < 60_000) return `${Math.round(ms / 1000)}s`;
  const minutes = Math.floor(ms / 60_000);
  const seconds = Math.round((ms % 60_000) / 1000);
  return seconds > 0 ? `${minutes}m ${seconds}s` : `${minutes}m`;
}

function formatTokens(tokens: number): string {
  if (tokens >= 1000) {
    return `${(tokens / 1000).toFixed(1)}k`;
  }
  return String(tokens);
}

function formatCost(cost: number): string {
  return `$${cost.toFixed(2)}`;
}

function logMeta(log: StructuredLog): string {
  const parts: string[] = [];
  if (log.duration_ms) parts.push(formatDuration(log.duration_ms));
  if (typeof log.exit_code === "number") parts.push(`exit ${log.exit_code}`);
  return parts.join(" · ");
}

function handoffLogContent(content: string): boolean {
  const trimmed = content.trim();
  if (!trimmed.startsWith("{")) return false;
  try {
    const value = JSON.parse(trimmed) as Record<string, unknown>;
    return "delivered" in value || "summary" in value || "next_brief" in value;
  } catch {
    return false;
  }
}

function runTotals(run: Run, events: RunEvent[]) {
  let tokens =
    Number(run.input_tokens ?? 0) +
    Number(run.output_tokens ?? 0) +
    Number(run.cache_read_tokens ?? 0);
  let cost = Number(run.cost_usd ?? 0);
  let tools = Number(run.tool_calls ?? 0);
  let durationMs = 0;
  if (run.started_at) {
    const end = run.finished_at ? new Date(run.finished_at) : new Date();
    durationMs = Math.max(
      0,
      end.getTime() - new Date(run.started_at).getTime(),
    );
  }
  if (tokens === 0 && cost === 0 && tools === 0) {
    for (const event of events) {
      const log = structuredLog(event);
      if (!log) continue;
      if (log.type === "done" || log.type === "error") {
        tokens +=
          Number(log.input_tokens ?? 0) +
          Number(log.output_tokens ?? 0) +
          Number(log.cache_read_tokens ?? 0);
        cost += Number(log.cost_usd ?? 0);
        tools += Number(log.tool_calls ?? 0);
      } else if (log.type === "tool" || log.type === "bash") {
        tools += 1;
      }
    }
  }
  return { tokens, cost, tools, durationMs };
}

type RunLogPanelProps = {
  slug: string;
  issueId: string;
  run: Run;
  canCancel: boolean;
};

export function RunLogPanel({
  slug,
  issueId,
  run,
  canCancel,
}: RunLogPanelProps) {
  const queryClient = useQueryClient();
  const active = run.status === "running" || run.status === "queued";
  const events = useRunEvents(slug, run.id, active);
  const listRef = useRef<HTMLDivElement>(null);
  const [follow, setFollow] = useState(true);
  const [confirming, setConfirming] = useState(false);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (follow && listRef.current) {
      listRef.current.scrollTop = listRef.current.scrollHeight;
    }
  }, [events.data, follow]);

  async function cancel() {
    setPending(true);
    setError(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/runs/${encodeURIComponent(run.id)}/cancel`,
        { method: "POST" },
      );
      await queryClient.invalidateQueries({
        queryKey: ["issue", slug, issueId],
      });
      await queryClient.invalidateQueries({ queryKey: ["runs", slug] });
      await queryClient.invalidateQueries({
        queryKey: ["run-events", slug, run.id],
      });
      setConfirming(false);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "取消失败，请重试。");
    } finally {
      setPending(false);
    }
  }

  const executor = run.runtime_name ? run.runtime_name : "Mock Runner";
  const status = statusLabels[run.status] ?? run.status;
  const sandbox =
    run.sandbox_kind === "container" && run.sandbox_ref
      ? `容器 · ${run.sandbox_ref}`
      : "宿主直接执行";
  const visibleEvents = (events.data?.events ?? []).filter(
    (event) => !handoffLogContent(event.content),
  );
  const silentMode = visibleEvents.some(
    (event) => structuredLog(event)?.type === "heartbeat",
  );
  const lastRetry = active
    ? [...visibleEvents].reverse().find((event) => event.kind === "retry")
    : undefined;
  const retryPayload = lastRetry?.payload as
    | { attempt?: number; max_attempts?: number; failure_subtype?: string }
    | undefined;
  const totals = runTotals(run, visibleEvents);
  const showSummary = run.status === "succeeded" || run.status === "failed";

  return (
    <div>
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <p className="text-sm font-semibold">
            {executor} · {status}
          </p>
          <p className="mt-1 text-[13px] leading-relaxed text-ink-muted">
            第 {run.attempt} / {run.max_attempts} 次 · {sandbox}
            {run.started_at
              ? ` · 开始于 ${formatDateTime(run.started_at)}`
              : ` · 已创建 ${formatDateTime(run.created_at)}`}
          </p>
        </div>
        {canCancel && active ? (
          confirming ? (
            <div className="flex items-center gap-2">
              <button
                type="button"
                onClick={cancel}
                disabled={pending}
                className="inline-flex min-h-9 items-center justify-center rounded-[8px] bg-danger px-3 py-1.5 text-[13px] font-semibold text-white disabled:opacity-60"
              >
                {pending ? "取消中…" : "确认取消"}
              </button>
              <button
                type="button"
                onClick={() => setConfirming(false)}
                disabled={pending}
                className="inline-flex min-h-9 items-center justify-center rounded-[8px] bg-paper-deep px-3 py-1.5 text-[13px] font-semibold disabled:opacity-60"
              >
                返回
              </button>
            </div>
          ) : (
            <button
              type="button"
              onClick={() => setConfirming(true)}
              className="inline-flex min-h-9 items-center justify-center rounded-[8px] bg-danger-soft px-3 py-1.5 text-[13px] font-semibold text-danger hover:bg-danger-soft/70"
            >
              取消运行
            </button>
          )
        ) : null}
      </div>

      {run.cancel_requested_at ? (
        <p className="mt-2 text-[13px] text-danger">
          已请求取消，等待执行器终止进程。
        </p>
      ) : null}
      {lastRetry ? (
        <p className="mt-2 rounded-[8px] border border-[rgba(91,141,184,0.35)] bg-[rgba(91,141,184,0.1)] px-2.5 py-2 text-[12.5px] leading-relaxed text-[#3a5a7a]">
          {retryPayload?.failure_subtype ?? "基础设施故障"}，平台正在自动重试
          {retryPayload?.attempt && retryPayload?.max_attempts
            ? `（第 ${retryPayload.attempt}/${retryPayload.max_attempts} 次）`
            : ""}
          ，无需操作。
        </p>
      ) : null}
      {run.error_message ? (
        <p className="mt-2 text-[13px] text-danger">{run.error_message}</p>
      ) : null}
      {error ? <FormError>{error}</FormError> : null}

      <div
        ref={listRef}
        onScroll={(event) => {
          const element = event.currentTarget;
          setFollow(
            element.scrollHeight - element.scrollTop - element.clientHeight <
              24,
          );
        }}
        className="mt-3 max-h-[420px] overflow-y-auto rounded-[12px] bg-[#14262d] px-4 py-3 text-[13px] leading-[1.65] text-[#d7e4e6]"
        aria-label="运行日志"
      >
        {events.isPending ? (
          <p className="text-[#9eb2b8]">正在读取日志…</p>
        ) : events.isError ? (
          <p className="text-[#ee9a92]">日志读取失败。</p>
        ) : visibleEvents.length === 0 ? (
          <p className="text-[#829ba3]">
            {run.status === "queued"
              ? "run 已创建，等待 daemon 认领…"
              : active
                ? "正在等待第一行日志… daemon 认领 run 后会实时出现在这里"
                : "这次运行没有输出。"}
            {active ? (
              <span
                aria-hidden="true"
                className="ml-1 inline-block h-3 w-1.5 animate-pulse bg-[#9eb2b8] align-middle"
              />
            ) : null}
          </p>
        ) : (
          <>
            {silentMode ? (
              <p className="mb-2 rounded-[8px] border border-dashed border-[rgba(237,199,127,0.4)] px-2.5 py-2 text-[12px] leading-relaxed text-[#edc77f]">
                心跳只说明进程存活，不代表正在读取文件；文件变更仅统计运行启动后的新写入，构建产物目录已忽略
              </p>
            ) : null}
            {visibleEvents.map((event) => {
              const log = structuredLog(event);
              if (!log) {
                return (
                  <p
                    key={event.id}
                    className={`grid grid-cols-[64px_minmax(0,1fr)] gap-x-2.5 whitespace-pre-wrap break-words py-[3px] sm:grid-cols-[74px_minmax(0,1fr)] ${
                      event.kind === "stderr"
                        ? "text-[#ee9a92]"
                        : event.kind === "retry"
                          ? "text-[#9ec7ee]"
                          : event.kind === "status"
                            ? "text-[#edc77f]"
                            : "text-[#d7e4e6]"
                    }`}
                  >
                    <span className="text-[#829ba3]">
                      {formatClock(event.created_at)}
                    </span>
                    <span className="min-w-0 [overflow-wrap:anywhere]">
                      {event.content}
                    </span>
                  </p>
                );
              }
              const tag = logTags[log.type] ?? {
                label: "日志",
                color: "#9eb2b8",
                background: "rgba(255,255,255,0.06)",
              };
              const meta = logMeta(log);
              return (
                <div
                  key={event.id}
                  className="grid grid-cols-[64px_auto_minmax(0,1fr)] items-baseline gap-x-2 gap-y-1 py-2 sm:grid-cols-[74px_64px_minmax(0,1fr)_auto] sm:gap-x-2.5 sm:gap-y-0.5 sm:py-[3px]"
                >
                  <span className="col-start-1 row-start-1 text-[#829ba3]">
                    {formatClock(event.created_at)}
                  </span>
                  <span
                    className="col-start-2 row-start-1 inline-block justify-self-start rounded-[6px] px-1.5 py-px text-center text-[11px] leading-[1.6]"
                    style={{
                      color: tag.color,
                      backgroundColor: tag.background,
                    }}
                  >
                    {tag.label}
                  </span>
                  <div className="col-span-3 col-start-1 row-start-2 min-w-0 [overflow-wrap:anywhere] sm:col-span-1 sm:col-start-3 sm:row-start-1">
                    <div
                      className={
                        log.type === "error"
                          ? "text-[#ee9a92]"
                          : "text-[#d7e4e6]"
                      }
                    >
                      {log.title}
                    </div>
                    {log.detail ? (
                      <div className="text-[12px] text-[#829ba3] [overflow-wrap:anywhere]">
                        {log.detail}
                      </div>
                    ) : null}
                  </div>
                  <span className="col-start-3 row-start-1 whitespace-nowrap text-right text-[12px] text-[#829ba3] sm:col-start-4">
                    {meta}
                  </span>
                </div>
              );
            })}
          </>
        )}
        {active && visibleEvents.length > 0 ? (
          <div className="grid grid-cols-[64px_auto_minmax(0,1fr)] items-baseline gap-x-2 gap-y-1 py-2 sm:grid-cols-[74px_64px_minmax(0,1fr)_auto] sm:gap-x-2.5 sm:gap-y-0.5 sm:py-[3px]">
            <span className="col-start-1 row-start-1" />
            <span
              className="col-start-2 row-start-1 inline-block justify-self-start rounded-[6px] px-1.5 py-px text-center text-[11px] leading-[1.6]"
              style={
                silentMode
                  ? {
                      color: "#edc77f",
                      backgroundColor: "rgba(201,162,75,0.16)",
                    }
                  : { color: "#9eb2b8", backgroundColor: "transparent" }
              }
            >
              live
            </span>
            <div className="col-span-3 col-start-1 row-start-2 text-[#9eb2b8] sm:col-span-1 sm:col-start-3 sm:row-start-1">
              {silentMode ? "等待下一次心跳 · 每 30 秒一次" : "正在等待事件…"}
            </div>
            <span className="col-start-3 row-start-1 sm:col-start-4" />
          </div>
        ) : null}
      </div>

      {showSummary && !events.isPending ? (
        <div className="mt-2 flex flex-wrap gap-x-3.5 gap-y-1 rounded-[8px] bg-paper-deep px-2.5 py-2 text-[12px] text-ink-muted">
          <span>
            合计{" "}
            <strong className="font-semibold text-ink">
              {formatTokens(totals.tokens)}
            </strong>{" "}
            tokens
          </span>
          <span>
            成本约{" "}
            <strong className="font-semibold text-ink">
              {formatCost(totals.cost)}
            </strong>
          </span>
          <span>
            耗时{" "}
            <strong className="font-semibold text-ink">
              {formatDuration(totals.durationMs)}
            </strong>
          </span>
          <span>
            工具调用{" "}
            <strong className="font-semibold text-ink">
              {totals.tools} 次
            </strong>
          </span>
        </div>
      ) : null}

      {active && !follow ? (
        <button
          type="button"
          onClick={() => setFollow(true)}
          className={`${buttonPrimaryClass} mt-2 min-h-8 px-3 py-1 text-[12px]`}
        >
          跟随最新日志
        </button>
      ) : null}

      <p className="mt-3 text-[12px] leading-relaxed text-ink-muted">
        日志在服务端和 daemon 双层脱敏，结构化事件按类型展示，单条上限 8000
        字符。
      </p>
    </div>
  );
}
