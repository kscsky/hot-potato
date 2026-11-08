"use client";

import { useParams } from "next/navigation";
import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import type { Adapter, Runtime } from "@/lib/api/types";
import { formatDateTime } from "@/lib/issues";
import { useAdapterCatalog, useRuntimeDetail } from "@/lib/hooks/platform-v2";
import { useRuntimes } from "@/lib/hooks/workspace-data";
import { buttonGhostClass, buttonSecondaryClass } from "@/components/ui/form";
import {
  Card,
  CardHead,
  CopyButton,
  EmptyState,
  ErrorState,
  LoadingBlock,
  PageHeader,
  Pill,
} from "@/components/ui/platform";

export default function AdaptersPage() {
  const params = useParams<{ workspace: string }>();
  const slug = params.workspace;
  const runtimes = useRuntimes(slug);
  const catalog = useAdapterCatalog();
  const queryClient = useQueryClient();
  const [expanded, setExpanded] = useState<string | null>(null);

  const adapters = catalog.data?.adapters ?? [];
  const runtimeList = runtimes.data?.runtimes ?? [];

  function refreshAll() {
    void queryClient.invalidateQueries({ queryKey: ["runtimes", slug] });
    void queryClient.invalidateQueries({ queryKey: ["runtime", slug] });
  }

  if (runtimes.isPending || catalog.isPending) {
    return (
      <div>
        <PageHeader
          title="谁能跑哪种 Agent。"
          subtitle="加载完成前不显示半截诊断。"
        />
        <LoadingBlock rows={3} label="正在收集运行时与适配器信息…" />
      </div>
    );
  }

  return (
    <div className="hp-rise">
      <PageHeader
        title="谁能跑哪种 Agent。"
        subtitle="适配器由 daemon 本机声明；服务端只派发 ID，不保存 CLI 路径和参数。"
        actions={
          <button
            type="button"
            onClick={refreshAll}
            className={buttonSecondaryClass}
          >
            全部重新诊断
          </button>
        }
      />

      {runtimes.isError ? (
        <ErrorState error={runtimes.error} onRetry={() => runtimes.refetch()} />
      ) : runtimeList.length === 0 ? (
        <div className="mt-6">
          <EmptyState
            icon="⌁"
            title="还没有运行时。"
            copy="接入一台 daemon 后，它会通过心跳声明本机可用的适配器。"
          />
        </div>
      ) : (
        <div className="mt-6 space-y-4">
          {runtimeList.map((runtime) => (
            <RuntimeAdapterCard
              key={runtime.id}
              slug={slug}
              runtime={runtime}
              adapters={adapters}
              expanded={expanded === runtime.id}
              onToggle={() =>
                setExpanded(expanded === runtime.id ? null : runtime.id)
              }
            />
          ))}
        </div>
      )}

      <Card className="mt-5">
        <CardHead title="适配器目录" meta="SERVER CATALOG" />
        <div className="mt-3 grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
          {adapters.map((adapter) => (
            <div key={adapter.id} className="rounded-[12px] bg-paper p-3.5">
              <div className="flex items-center justify-between gap-2">
                <strong className="text-[14px]">{adapter.name}</strong>
                <Pill tone="info">{adapter.id}</Pill>
              </div>
              <p className="mt-2 text-[12px] text-ink-muted">
                {adapter.capabilities.join(" · ") || "基础 prompt 能力"}
              </p>
            </div>
          ))}
        </div>
      </Card>
    </div>
  );
}

function RuntimeAdapterCard({
  slug,
  runtime,
  adapters,
  expanded,
  onToggle,
}: {
  slug: string;
  runtime: Runtime;
  adapters: Adapter[];
  expanded: boolean;
  onToggle: () => void;
}) {
  const legacy = runtime.adapters.length === 0;
  const declared = legacy ? ["claude"] : runtime.adapters;
  return (
    <Card>
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <div className="flex flex-wrap items-center gap-2">
            <h2 className="text-lg font-semibold">{runtime.name}</h2>
            <Pill tone={runtime.online ? "ok" : "danger"}>
              {runtime.online ? "在线" : "离线"}
            </Pill>
            {runtime.sandbox_kind === "container" ? (
              <Pill tone="info">sandbox</Pill>
            ) : null}
            {legacy ? (
              <Pill tone="warn">旧 daemon · 按 claude 兼容</Pill>
            ) : null}
          </div>
          <p className="mt-1 text-[12px] text-ink-muted">
            {runtime.version || "版本未知"} · 最近心跳{" "}
            {runtime.last_seen_at
              ? formatDateTime(runtime.last_seen_at)
              : "从未"}
          </p>
        </div>
        <button type="button" onClick={onToggle} className={buttonGhostClass}>
          {expanded ? "收起诊断" : "诊断"}
        </button>
      </div>
      <div className="mt-3 flex flex-wrap gap-2">
        {adapters.map((adapter) => {
          const available = declared.includes(adapter.id);
          return (
            <Pill key={adapter.id} tone={available ? "ok" : "muted"}>
              {available ? "✓" : "○"} {adapter.id}
            </Pill>
          );
        })}
      </div>
      {expanded ? <RuntimeDiagnostics slug={slug} runtime={runtime} /> : null}
    </Card>
  );
}

function RuntimeDiagnostics({
  slug,
  runtime,
}: {
  slug: string;
  runtime: Runtime;
}) {
  const detail = useRuntimeDetail(slug, runtime.id);
  if (detail.isPending) {
    return (
      <div
        className="mt-4 rounded-[12px] bg-paper p-4 text-[13px] text-ink-muted"
        aria-busy="true"
      >
        <div className="h-3 w-1/3 animate-pulse rounded bg-line" />
        <div className="mt-2 h-3 w-2/3 animate-pulse rounded bg-line" />
      </div>
    );
  }
  if (detail.isError) {
    return (
      <div className="mt-4 rounded-[12px] bg-danger-soft p-4 text-[13px] text-danger">
        诊断加载失败，请稍后重试。
      </div>
    );
  }
  const statuses = detail.data.adapter_status ?? [];
  const missing = statuses.filter((item) => !item.available);
  return (
    <div className="mt-4 rounded-[12px] bg-paper p-4">
      <p className="text-[13px] font-semibold">诊断结果</p>
      <div className="mt-2 space-y-1.5">
        {statuses.map((item) => (
          <div
            key={item.id}
            className="flex flex-wrap items-center justify-between gap-2 rounded-[8px] bg-paper-raised px-3 py-2 text-[12px]"
          >
            <span className="font-mono">{item.id}</span>
            <span className={item.available ? "text-leaf" : "text-danger"}>
              {item.available
                ? "doctor 通过"
                : item.declared
                  ? "声明但不可用"
                  : "未声明"}
            </span>
          </div>
        ))}
      </div>
      {missing.length > 0 ? (
        <div className="mt-3 rounded-[10px] bg-warning-soft p-3 text-[12px] leading-relaxed text-warning-ink">
          <p className="font-semibold">有适配器没有通过诊断。</p>
          <p className="mt-1">
            在 daemon 机器上安装对应 CLI 并登录，然后重启 daemon：
          </p>
          <div className="mt-2 flex flex-wrap items-center gap-2 rounded-[8px] bg-paper-raised px-2.5 py-2 font-mono">
            <code>{missing.map((item) => item.id).join(" / ")} doctor</code>
            <CopyButton
              value={`${missing.map((item) => item.id).join(" ")} doctor`}
            />
          </div>
        </div>
      ) : (
        <p className="mt-3 text-[12px] text-leaf">
          所有声明的适配器都通过了诊断。
        </p>
      )}
    </div>
  );
}
