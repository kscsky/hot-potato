"use client";

import { useCallback, useEffect, useState, type ReactNode } from "react";
import { API_BASE_URL } from "@/lib/api/client";
import type { Statusz } from "@/lib/api/types";
import { SiteShell } from "@/components/site/site-shell";
import { StatePanel } from "@/components/ui/state-panel";
import { Card, CardHead, PageHeader, Pill } from "@/components/ui/platform";
import { buttonPrimaryClass } from "@/components/ui/form";

export default function StatusPage() {
  const [status, setStatus] = useState<Statusz | null>(null);
  const [error, setError] = useState(false);
  const [latency, setLatency] = useState<number | null>(null);
  const [lastUpdated, setLastUpdated] = useState<string | null>(null);

  const load = useCallback(async () => {
    const started = performance.now();
    try {
      const response = await fetch(`${API_BASE_URL}/statusz`, {
        cache: "no-store",
      });
      const body = (await response.json()) as Statusz;
      setStatus(body);
      setError(false);
      setLatency(Math.round(performance.now() - started));
      setLastUpdated(new Date().toLocaleTimeString("zh-CN"));
    } catch {
      setError(true);
    }
  }, []);

  useEffect(() => {
    const kickoff = window.setTimeout(() => void load(), 0);
    const timer = window.setInterval(() => void load(), 15000);
    return () => {
      window.clearTimeout(kickoff);
      window.clearInterval(timer);
    };
  }, [load]);

  if (error) {
    return (
      <SiteShell>
        <StatePanel
          icon="warning"
          title="状态取不回来。"
          actions={
            <button
              type="button"
              className={buttonPrimaryClass}
              onClick={() => void load()}
            >
              立即重试
            </button>
          }
          note="页面会每 15 秒自动重试。"
        >
          /statusz 没有响应。如果你在用自托管实例，先确认 API 进程还在。
        </StatePanel>
      </SiteShell>
    );
  }

  if (!status) {
    return (
      <SiteShell>
        <PageHeader
          title="系统状态。"
          subtitle="每 15 秒自动刷新；数据来自 /statusz。"
        />
        <p className="mt-8 text-sm text-ink-muted" role="status">
          正在读取状态…
        </p>
      </SiteShell>
    );
  }

  const databaseOK = status.database === "ok";
  const runtimesWarn =
    status.runtimes.total > 0 && status.runtimes.online === 0;
  const overallOK = status.status === "ok" && databaseOK;

  return (
    <SiteShell>
      <PageHeader
        title="系统状态。"
        subtitle="每 15 秒自动刷新；数据来自 /statusz。"
      />

      <Card className="mt-5">
        <CardHead
          title="当前"
          actions={
            <Pill tone={overallOK ? "ok" : "warn"}>
              {overallOK ? "全部正常" : "部分故障"}
            </Pill>
          }
        />
        <div className="mt-3 divide-y divide-line">
          <StatusRow
            label="API"
            meta={latency === null ? "等待首次响应" : `响应 ${latency}ms`}
            pill={<Pill tone="ok">正常</Pill>}
          />
          <StatusRow
            label="数据库"
            meta={databaseOK ? "连接正常" : "连接异常"}
            pill={
              <Pill tone={databaseOK ? "ok" : "warn"}>
                {databaseOK ? "正常" : "降级"}
              </Pill>
            }
          />
          <StatusRow
            label="队列"
            meta={`排队 ${status.queue.queued} · 运行 ${status.queue.running}`}
            pill={
              <Pill tone="muted">
                {status.queue.queued + status.queue.running === 0
                  ? "空闲"
                  : "有任务"}
              </Pill>
            }
          />
          <StatusRow
            label="daemon 心跳"
            meta={`在线 ${status.runtimes.online} / 总数 ${status.runtimes.total}`}
            pill={
              <Pill tone={runtimesWarn ? "warn" : "ok"}>
                {runtimesWarn ? "全部离线" : "正常"}
              </Pill>
            }
          />
          <StatusRow
            label="版本"
            meta={`Release ${status.release || "—"}`}
            pill={<Pill tone="muted">{status.instance}</Pill>}
          />
        </div>
      </Card>

      <p className="mt-4 text-[13px] text-ink-muted">
        启动时间：{new Date(status.started_at).toLocaleString("zh-CN")}
        {lastUpdated ? ` · 最近刷新 ${lastUpdated}` : null}
      </p>
    </SiteShell>
  );
}

function StatusRow({
  label,
  meta,
  pill,
}: {
  label: string;
  meta: string;
  pill: ReactNode;
}) {
  return (
    <div className="flex items-center justify-between gap-4 py-3.5">
      <div className="min-w-0">
        <p className="text-sm font-semibold">{label}</p>
        <p className="mt-0.5 truncate text-[13px] text-ink-muted">{meta}</p>
      </div>
      {pill}
    </div>
  );
}
