"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { Run } from "@/lib/api/types";
import { useRunEvents } from "@/lib/hooks/workspace-data";
import {
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
} from "@/components/ui/form";
import { formatDateTime } from "@/lib/issues";

const statusLabels: Record<string, string> = {
  queued: "排队中",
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

  return (
    <div className="mt-5 rounded-md border border-line bg-paper p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <p className="font-mono text-[10px] uppercase tracking-wider text-ink-muted">
            执行日志
          </p>
          <p className="mt-1 text-sm">
            <span className="font-medium">{executor}</span>
            <span className="text-ink-muted">
              {" "}
              · 第 {run.attempt} / {run.max_attempts} 次 · {status}
              {run.sandbox_kind === "container"
                ? ` · 容器沙箱 · ${run.sandbox_ref}`
                : ""}
              {run.started_at
                ? ` · 开始于 ${formatDateTime(run.started_at)}`
                : ""}
            </span>
          </p>
        </div>
        {canCancel && active ? (
          confirming ? (
            <div className="flex items-center gap-2">
              <button
                type="button"
                onClick={cancel}
                disabled={pending}
                className="rounded-md bg-danger px-3 py-2 text-xs font-medium text-paper-raised disabled:opacity-60"
              >
                {pending ? "取消中…" : "确认取消"}
              </button>
              <button
                type="button"
                onClick={() => setConfirming(false)}
                disabled={pending}
                className={buttonSecondaryClass}
              >
                返回
              </button>
            </div>
          ) : (
            <button
              type="button"
              onClick={() => setConfirming(true)}
              className="rounded-md border border-danger/50 px-3 py-2 text-xs font-medium text-danger hover:bg-danger/5"
            >
              取消运行
            </button>
          )
        ) : null}
      </div>

      {run.cancel_requested_at ? (
        <p className="mt-2 text-xs text-danger">
          已请求取消，等待执行器终止进程。
        </p>
      ) : null}

      {run.error_message ? (
        <p className="mt-2 text-xs text-danger">{run.error_message}</p>
      ) : null}

      {error ? <FormError>{error}</FormError> : null}

      <details open={active} className="mt-3">
        <summary className="cursor-pointer text-xs font-medium text-ink-muted hover:text-ink">
          查看输出（{events.data?.events.length ?? 0} 行）
        </summary>
        <div
          ref={listRef}
          onScroll={(event) => {
            const element = event.currentTarget;
            setFollow(
              element.scrollHeight - element.scrollTop - element.clientHeight <
                24,
            );
          }}
          className="mt-2 max-h-64 overflow-y-auto rounded bg-ink/95 p-3 font-mono text-[11px] leading-relaxed text-paper"
        >
          {events.isPending ? (
            <p className="text-paper/70">正在读取日志…</p>
          ) : events.isError ? (
            <p className="text-ember">日志读取失败。</p>
          ) : events.data.events.length === 0 ? (
            <p className="text-paper/60">
              {active ? "等待第一行输出…" : "这次运行没有输出。"}
            </p>
          ) : (
            events.data.events.map((event) => (
              <p
                key={event.id}
                className={
                  event.kind === "stderr"
                    ? "whitespace-pre-wrap break-words text-ember"
                    : event.kind === "status"
                      ? "whitespace-pre-wrap break-words text-butter"
                      : "whitespace-pre-wrap break-words text-paper/90"
                }
              >
                {event.content}
              </p>
            ))
          )}
        </div>
        {active && !follow ? (
          <button
            type="button"
            onClick={() => setFollow(true)}
            className={`${buttonPrimaryClass} mt-2 text-xs`}
          >
            跟随最新日志
          </button>
        ) : null}
      </details>
    </div>
  );
}
