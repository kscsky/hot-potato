"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { Run } from "@/lib/api/types";
import { useRunEvents } from "@/lib/hooks/workspace-data";
import { buttonPrimaryClass, FormError } from "@/components/ui/form";
import { formatDateTime } from "@/lib/issues";

const statusLabels: Record<string, string> = {
  queued: "等待认领",
  running: "运行中",
  succeeded: "已成功",
  failed: "失败",
  cancelled: "已取消",
};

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
    run.sandbox_kind === "container"
      ? `容器 · ${run.sandbox_ref || "node:22-alpine"}`
      : "宿主直接执行";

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
        className="mt-3 max-h-[320px] overflow-y-auto rounded-[12px] bg-[#14262d] px-4 py-3 text-[13px] leading-[1.65] text-[#d7e4e6]"
        aria-label="运行日志"
      >
        {events.isPending ? (
          <p className="text-[#9eb2b8]">正在读取日志…</p>
        ) : events.isError ? (
          <p className="text-[#ee9a92]">日志读取失败。</p>
        ) : events.data.events.length === 0 ? (
          <p className="text-[#829ba3]">
            {run.status === "queued"
              ? "run 已创建，等待 daemon 认领…"
              : active
                ? "daemon 已认领，等待第一行输出…"
                : "这次运行没有输出。"}
            {active ? (
              <span
                aria-hidden="true"
                className="ml-1 inline-block h-3 w-1.5 animate-pulse bg-[#9eb2b8] align-middle"
              />
            ) : null}
          </p>
        ) : (
          events.data.events.map((event) => (
            <p
              key={event.id}
              className={`whitespace-pre-wrap break-words ${
                event.kind === "stderr"
                  ? "text-[#ee9a92]"
                  : event.kind === "status"
                    ? "text-[#edc77f]"
                    : "text-[#d7e4e6]"
              }`}
            >
              <span className="mr-2 inline-block w-[64px] shrink-0 text-[#829ba3]">
                {new Date(event.created_at).toLocaleTimeString("zh-CN", {
                  hour: "2-digit",
                  minute: "2-digit",
                  second: "2-digit",
                  hour12: false,
                })}
              </span>
              {event.content}
            </p>
          ))
        )}
      </div>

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
        日志在服务端和 daemon 双层脱敏，单条上限 8000 字符。
      </p>
    </div>
  );
}
