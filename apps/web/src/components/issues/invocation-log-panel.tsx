"use client";

import { useEffect, useRef, useState } from "react";
import type { InvocationEvent } from "@/lib/api/types";
import { useInvocationEvents } from "@/lib/hooks/workspace-data";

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

function structuredLog(event: InvocationEvent): StructuredLog | null {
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

function logMeta(log: StructuredLog): string {
  const parts: string[] = [];
  if (log.duration_ms) parts.push(formatDuration(log.duration_ms));
  if (typeof log.exit_code === "number") parts.push(`exit ${log.exit_code}`);
  return parts.join(" · ");
}

function resultJsonContent(content: string): boolean {
  const trimmed = content.trim();
  if (!trimmed.startsWith("{")) return false;
  try {
    const value = JSON.parse(trimmed) as Record<string, unknown>;
    return "delivered" in value || "summary" in value || "clarify" in value;
  } catch {
    return false;
  }
}

type InvocationLogPanelProps = {
  slug: string;
  invocationId: string | null | undefined;
  active: boolean;
  emptyText?: string;
};

export function InvocationLogPanel({
  slug,
  invocationId,
  active,
  emptyText = "等待 daemon 认领，第一行日志会实时出现在这里。",
}: InvocationLogPanelProps) {
  const events = useInvocationEvents(slug, invocationId, active);
  const listRef = useRef<HTMLDivElement>(null);
  const [follow, setFollow] = useState(true);

  useEffect(() => {
    if (follow && listRef.current) {
      listRef.current.scrollTop = listRef.current.scrollHeight;
    }
  }, [events.data, follow]);

  const visibleEvents = (events.data?.events ?? []).filter(
    (event) => !resultJsonContent(event.content),
  );

  return (
    <div
      ref={listRef}
      onScroll={(event) => {
        const element = event.currentTarget;
        setFollow(
          element.scrollHeight - element.scrollTop - element.clientHeight < 24,
        );
      }}
      className="max-h-[320px] overflow-y-auto rounded-[12px] bg-[#14262d] px-4 py-3 text-[13px] leading-[1.65] text-[#d7e4e6]"
      aria-label="预检日志"
    >
      {events.isPending ? (
        <p className="text-[#9eb2b8]">正在读取日志…</p>
      ) : events.isError ? (
        <p className="text-[#ee9a92]">日志读取失败。</p>
      ) : visibleEvents.length === 0 ? (
        <p className="text-[#829ba3]">
          {emptyText}
          {active ? (
            <span
              aria-hidden="true"
              className="ml-1 inline-block h-3 w-1.5 animate-pulse bg-[#9eb2b8] align-middle"
            />
          ) : null}
        </p>
      ) : (
        <>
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
                      log.type === "error" ? "text-[#ee9a92]" : "text-[#d7e4e6]"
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
          {active ? (
            <div className="grid grid-cols-[64px_auto_minmax(0,1fr)] items-baseline gap-x-2 gap-y-1 py-2 sm:grid-cols-[74px_64px_minmax(0,1fr)_auto] sm:gap-x-2.5 sm:gap-y-0.5 sm:py-[3px]">
              <span className="col-start-1 row-start-1" />
              <span className="col-start-2 row-start-1 inline-block justify-self-start rounded-[6px] px-1.5 py-px text-center text-[11px] leading-[1.6] text-[#9eb2b8]">
                live
              </span>
              <div className="col-span-3 col-start-1 row-start-2 text-[#9eb2b8] sm:col-span-1 sm:col-start-3 sm:row-start-1">
                正在等待事件…
              </div>
              <span className="col-start-3 row-start-1 sm:col-start-4" />
            </div>
          ) : null}
        </>
      )}
    </div>
  );
}
