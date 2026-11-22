"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useState } from "react";
import { useUsage } from "@/lib/hooks/platform";

const DAY_OPTIONS = [7, 30, 90] as const;

const PURPOSE_LABELS: Record<string, string> = {
  task_execution: "任务执行",
  clarification: "澄清预检",
  invocation: "旁路调用（@Agent）",
};

function formatTokens(value: number): string {
  if (value >= 1_000_000) {
    return `${(value / 1_000_000).toFixed(2)}M`;
  }
  if (value >= 1_000) {
    return `${(value / 1_000).toFixed(1)}k`;
  }
  return String(value);
}

function formatCost(value: number): string {
  return `$${value.toFixed(2)}`;
}

function formatDuration(ms: number | null | undefined): string {
  if (ms == null || ms <= 0) {
    return "—";
  }
  const totalSeconds = Math.round(ms / 1000);
  const minutes = Math.floor(totalSeconds / 60);
  const seconds = totalSeconds % 60;
  if (minutes >= 60) {
    return `${Math.floor(minutes / 60)}h ${minutes % 60}m`;
  }
  return `${minutes}m ${String(seconds).padStart(2, "0")}s`;
}

function formatRelative(value: string | null | undefined): string {
  if (!value) {
    return "—";
  }
  const diff = Date.now() - new Date(value).getTime();
  if (diff < 60_000) {
    return "刚刚";
  }
  if (diff < 3_600_000) {
    return `${Math.floor(diff / 60_000)} 分钟前`;
  }
  if (diff < 86_400_000) {
    return `${Math.floor(diff / 3_600_000)} 小时前`;
  }
  return `${Math.floor(diff / 86_400_000)} 天前`;
}

export default function UsagePage() {
  const params = useParams<{ workspace: string }>();
  const slug = params.workspace;
  const [days, setDays] = useState<number>(30);
  const usage = useUsage(slug, days);

  const data = usage.data;
  const totals = data?.totals;
  const successRate =
    totals && totals.succeeded + totals.failed + totals.cancelled > 0
      ? Math.round(
          (totals.succeeded /
            (totals.succeeded + totals.failed + totals.cancelled)) *
            100,
        )
      : null;
  const maxPurposeExecutions = Math.max(
    1,
    ...(data?.purposes ?? []).map((row) => row.executions),
  );

  return (
    <div className="hp-rise">
      <div className="flex flex-wrap items-end justify-between gap-7">
        <div>
          <h1 className="max-w-[900px] overflow-hidden font-display text-[clamp(36px,4vw,52px)] font-medium leading-[1.08] tracking-[-0.045em]">
            <span className="hp-title-reveal">用量。</span>
          </h1>
          <p className="mt-3.5 max-w-[650px] text-base leading-[1.65] text-ink-muted">
            按智能体汇总 token、成本和运行时长，数据来自每一次 run
            和旁路调用的上报。
          </p>
        </div>
        <div className="flex flex-wrap gap-1.5" aria-label="统计周期">
          {DAY_OPTIONS.map((option) => (
            <button
              key={option}
              type="button"
              aria-pressed={days === option}
              onClick={() => setDays(option)}
              className={`rounded-full px-3.5 py-2 text-[13px] font-semibold transition-colors ${
                days === option
                  ? "bg-slate text-white"
                  : "bg-paper-raised text-ink-muted hover:bg-teal-soft hover:text-ink"
              }`}
            >
              近 {option} 天
            </button>
          ))}
        </div>
      </div>

      {usage.isPending ? (
        <div className="mt-7 grid gap-4" aria-busy="true">
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            {[0, 1, 2, 3].map((index) => (
              <div
                key={index}
                className="h-28 animate-pulse rounded-[18px] bg-line/40"
              />
            ))}
          </div>
          <div className="h-64 animate-pulse rounded-[18px] bg-line/40" />
        </div>
      ) : usage.isError || !data || !totals ? (
        <div className="mt-7 rounded-lg border border-line bg-paper-raised p-6">
          <p className="text-ink-muted">
            用量数据加载失败。运行本身不受影响，稍后可以重新加载。
          </p>
          <button
            type="button"
            onClick={() => usage.refetch()}
            className="mt-3 rounded-md border border-line bg-paper px-3 py-2 text-sm font-medium hover:border-potato"
          >
            重新加载
          </button>
        </div>
      ) : totals.executions === 0 ? (
        <div className="mt-7 rounded-lg border border-dashed border-line p-8 text-center">
          <h2 className="font-display text-xl font-semibold">
            这个周期还没有运行。
          </h2>
          <p className="mx-auto mt-2 max-w-md text-sm leading-relaxed text-ink-muted">
            第一次 run 完成后，这里会显示 token、成本和耗时。
          </p>
          <Link
            href={`/w/${encodeURIComponent(slug)}/issues`}
            className="mt-4 inline-block rounded-md bg-slate px-4 py-2 text-sm font-semibold text-white"
          >
            去看任务
          </Link>
        </div>
      ) : (
        <>
          <div className="mt-7 grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            <div className="rounded-[18px] bg-paper-raised p-5">
              <p className="text-[12px] font-semibold uppercase tracking-[0.08em] text-ink-muted">
                总 tokens
              </p>
              <p className="mt-2 font-display text-3xl font-semibold">
                {formatTokens(totals.total_tokens)}
              </p>
              <p className="mt-1 text-[12px] text-ink-muted">
                输入 {formatTokens(totals.input_tokens)} · 输出{" "}
                {formatTokens(totals.output_tokens)} · 缓存{" "}
                {formatTokens(totals.cache_read_tokens)}
              </p>
            </div>
            <div className="rounded-[18px] bg-paper-raised p-5">
              <p className="text-[12px] font-semibold uppercase tracking-[0.08em] text-ink-muted">
                估算成本
              </p>
              <p className="mt-2 font-display text-3xl font-semibold">
                {formatCost(totals.cost_usd)}
              </p>
              <p className="mt-1 text-[12px] text-ink-muted">
                按各适配器上报的 cost_usd 汇总
              </p>
            </div>
            <div className="rounded-[18px] bg-paper-raised p-5">
              <p className="text-[12px] font-semibold uppercase tracking-[0.08em] text-ink-muted">
                运行次数
              </p>
              <p className="mt-2 font-display text-3xl font-semibold">
                {totals.executions}
              </p>
              <p className="mt-1 text-[12px] text-ink-muted">
                {successRate != null ? `成功率 ${successRate}% · ` : ""}失败{" "}
                {totals.failed} · 取消 {totals.cancelled}
              </p>
            </div>
            <div className="rounded-[18px] bg-paper-raised p-5">
              <p className="text-[12px] font-semibold uppercase tracking-[0.08em] text-ink-muted">
                平均耗时
              </p>
              <p className="mt-2 font-display text-3xl font-semibold">
                {formatDuration(totals.avg_duration_ms)}
              </p>
              <p className="mt-1 text-[12px] text-ink-muted">
                含任务执行、澄清预检与旁路调用
              </p>
            </div>
          </div>

          {totals.unreported > 0 ? (
            <div className="mt-4 flex gap-3 rounded-[14px] bg-teal-soft p-4 text-[13px] leading-relaxed text-ink">
              <span
                aria-hidden="true"
                className="flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-slate text-[11px] font-bold text-white"
              >
                i
              </span>
              <p>
                <strong>「未上报」不是 0。</strong>
                静默执行器（如 dsh headless）不回传 token
                和成本，对应行显示「未上报」，不计入总成本——实际花费会高于页面数字。本周期有{" "}
                {totals.unreported} 次运行未上报用量。
              </p>
            </div>
          ) : null}

          <section className="mt-6 rounded-[18px] bg-paper-raised p-5">
            <div className="flex flex-wrap items-baseline justify-between gap-2">
              <h2 className="font-display text-xl font-semibold">按智能体</h2>
              <span className="text-[12px] text-ink-muted">
                近 {data.days} 天
              </span>
            </div>
            <div className="mt-4 overflow-x-auto">
              <table className="w-full min-w-[720px] border-collapse text-left text-[13px]">
                <thead>
                  <tr className="border-b border-line text-[12px] text-ink-muted">
                    <th className="py-2 pr-4 font-semibold">智能体</th>
                    <th className="py-2 pr-4 font-semibold">适配器</th>
                    <th className="py-2 pr-4 text-right font-semibold">运行</th>
                    <th className="py-2 pr-4 text-right font-semibold">
                      tokens
                    </th>
                    <th className="py-2 pr-4 text-right font-semibold">成本</th>
                    <th className="py-2 pr-4 text-right font-semibold">
                      平均耗时
                    </th>
                    <th className="py-2 font-semibold">最后运行</th>
                  </tr>
                </thead>
                <tbody>
                  {data.agents.map((agent) => (
                    <tr
                      key={agent.agent_id}
                      className="border-b border-line/60"
                    >
                      <td className="py-2.5 pr-4 font-medium">
                        {agent.name || "（已删除智能体）"}
                      </td>
                      <td className="py-2.5 pr-4 text-ink-muted">
                        {agent.adapter_id || "—"}
                      </td>
                      <td className="py-2.5 pr-4 text-right tabular-nums">
                        {agent.executions}
                      </td>
                      <td className="py-2.5 pr-4 text-right tabular-nums">
                        {agent.unreported > 0 && agent.reported === 0 ? (
                          <span className="text-ink-muted">未上报</span>
                        ) : (
                          formatTokens(agent.total_tokens)
                        )}
                      </td>
                      <td className="py-2.5 pr-4 text-right tabular-nums">
                        {agent.unreported > 0 && agent.reported === 0 ? (
                          <span className="text-ink-muted">未上报</span>
                        ) : (
                          formatCost(agent.cost_usd)
                        )}
                      </td>
                      <td className="py-2.5 pr-4 text-right tabular-nums">
                        {formatDuration(agent.avg_duration_ms)}
                      </td>
                      <td className="py-2.5 text-ink-muted">
                        {formatRelative(agent.last_activity_at)}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <p className="mt-3 text-[12px] text-ink-muted">
              「未上报」表示该智能体本周期的运行都没有回传用量（静默执行器）。失败和取消的运行也计入运行次数。
            </p>
          </section>

          <section className="mt-4 rounded-[18px] bg-paper-raised p-5">
            <h2 className="font-display text-xl font-semibold">按用途</h2>
            <div className="mt-4 grid gap-3">
              {data.purposes.map((row) => (
                <div
                  key={row.purpose}
                  className="flex items-center gap-3 text-[13px]"
                >
                  <span className="w-36 shrink-0">
                    {PURPOSE_LABELS[row.purpose] ?? row.purpose}
                  </span>
                  <div className="h-2.5 flex-1 overflow-hidden rounded-full bg-paper-deep">
                    <div
                      className="h-full rounded-full bg-slate"
                      style={{
                        width: `${Math.max(
                          3,
                          Math.round(
                            (row.executions / maxPurposeExecutions) * 100,
                          ),
                        )}%`,
                      }}
                    />
                  </div>
                  <span className="w-40 shrink-0 text-right tabular-nums text-ink-muted">
                    {row.executions} 次 · {formatCost(row.cost_usd)}
                  </span>
                </div>
              ))}
            </div>
          </section>
        </>
      )}
    </div>
  );
}
