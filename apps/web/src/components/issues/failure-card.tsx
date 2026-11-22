"use client";

import { useMemo, useState } from "react";
import type { Artifact, Run, RunEvent, Turn } from "@/lib/api/types";
import { useIssueArtifacts } from "@/lib/hooks/platform";
import { useRunEvents } from "@/lib/hooks/workspace-data";
import { downloadURL } from "./file-preview";

type FailureClass = "infra" | "parse" | "exit" | "timeout";

type ClassMeta = {
  label: string;
  heroBackground: string;
  chipColor: string;
  chipBorder: string;
  chipBackground: string;
  rail: string;
  title: string;
  tldr: (subtype: string) => string;
  factTitle: string;
  factBody: (subtype: string) => string;
  primary: { opt: string; headline: string; body: string; resume: boolean };
  secondary: {
    opt: string;
    headline: string;
    body: string;
    action: "reassign" | "edit" | "fresh";
  };
};

const classOrder: FailureClass[] = ["infra", "parse", "exit", "timeout"];

const classMeta: Record<FailureClass, ClassMeta> = {
  infra: {
    label: "基础设施故障",
    heroBackground:
      "radial-gradient(120% 160% at 8% -20%, rgba(126,160,224,0.20), transparent 55%)," +
      "radial-gradient(90% 140% at 96% 0%, rgba(232,170,69,0.10), transparent 50%)," +
      "linear-gradient(180deg, #232f45 0%, #1d2733 100%)",
    chipColor: "#b9cdf2",
    chipBorder: "rgba(126,160,224,0.6)",
    chipBackground: "rgba(90,124,200,0.18)",
    rail: "#5a7cc8",
    title: "这一棒中断了 · 不是模型的问题",
    tldr: (subtype) =>
      `${subtype || "模型网关或网络故障"}——请求没有正常到达模型。平台已自动指数退避重试，` +
      `仍未能恢复。现场（提示词、已产出文件、澄清记录）完整保留，可以从断点继续，不用从头再来。`,
    factTitle: "为什么是「基础设施故障」",
    factBody: () =>
      "失败发生在模型生成之前：进程输出里出现网关 5xx / 连接中断特征。这类故障平台负责自动恢复；" +
      "模型自身的问题（输出不合规、答非所问）不会进入自动重试——重试解决不了犯蠢。",
    primary: {
      opt: "推荐 · 环境恢复后",
      headline: "从断点继续",
      body: "澄清记录与已产出文件原样保留，只重跑执行段。适合网关临时故障。",
      resume: true,
    },
    secondary: {
      opt: "备选 · 通道长期不可用",
      headline: "换一个智能体跑",
      body: "把这一棒改派给走其他通道的智能体，绕开故障网关。",
      action: "reassign",
    },
  },
  parse: {
    label: "结果解析失败",
    heroBackground:
      "radial-gradient(120% 160% at 8% -20%, rgba(232,170,69,0.20), transparent 55%)," +
      "radial-gradient(90% 140% at 96% 0%, rgba(194,94,82,0.16), transparent 50%)," +
      "linear-gradient(180deg, #3d2f1c 0%, #2c2620 100%)",
    chipColor: "#f2cf96",
    chipBorder: "rgba(232,170,69,0.6)",
    chipBackground: "rgba(232,170,69,0.14)",
    rail: "#e8aa45",
    title: "模型跑完了，但交回来的东西没法用",
    tldr: () =>
      "进程正常结束，但输出里找不到结构化的交接结果。这属于「模型没按约定交付」——" +
      "平台不自动重试，原样重跑大概率得到同样结果。先看原始输出，再决定改提示词还是换模型。",
    factTitle: "为什么是「结果解析失败」",
    factBody: () =>
      "进程退出码 0、网关正常、时长合理——执行链路没有问题；但输出里没有 HANDOFF_RESULT " +
      "契约标记。问题出在模型侧，归类为模型输出不合规，原始输出已完整留档。",
    primary: {
      opt: "先试这个",
      headline: "原样重跑这一棒",
      body: "模型输出有随机性，同样的提示词再跑一次，多半能交出契约。",
      resume: false,
    },
    secondary: {
      opt: "反复出现时",
      headline: "换智能体 / 改提示词",
      body: "同一个模型连续不交契约，说明它跟不上约定——改派或补充任务说明。",
      action: "reassign",
    },
  },
  exit: {
    label: "进程退出码非零",
    heroBackground:
      "radial-gradient(120% 160% at 8% -20%, rgba(232,170,69,0.20), transparent 55%)," +
      "radial-gradient(90% 140% at 96% 0%, rgba(194,94,82,0.16), transparent 50%)," +
      "linear-gradient(180deg, #3d2f1c 0%, #2c2620 100%)",
    chipColor: "#f2cf96",
    chipBorder: "rgba(232,170,69,0.6)",
    chipBackground: "rgba(232,170,69,0.14)",
    rail: "#e8aa45",
    title: "智能体进程异常退出",
    tldr: (subtype) =>
      `CLI 进程以非零状态退出（${subtype || "exit code 非零"}），stderr 里没有网关故障特征，` +
      `所以没有自动重试。原始输出已留档，展开可以看进程最后说了什么。`,
    factTitle: "为什么是「进程退出码非零」",
    factBody: () =>
      "stderr 未命中网关/网络特征，无法归因到基础设施——按进程自身异常处理。" +
      "常见原因：CLI 参数不被识别、配额耗尽、本地环境缺依赖。",
    primary: {
      opt: "先试这个",
      headline: "基于现状重跑",
      body: "沿用运行目录与已产出文件，让智能体接着上一次的位置继续。",
      resume: true,
    },
    secondary: {
      opt: "怀疑提示词时",
      headline: "全新重试",
      body: "清空运行目录从零开始，适合上一次的方向本身就是错的。",
      action: "fresh",
    },
  },
  timeout: {
    label: "超时",
    heroBackground:
      "radial-gradient(120% 160% at 8% -20%, rgba(150,158,172,0.18), transparent 55%)," +
      "linear-gradient(180deg, #2c3138 0%, #23272d 100%)",
    chipColor: "#c7ccd4",
    chipBorder: "rgba(150,158,172,0.55)",
    chipBackground: "rgba(150,158,172,0.14)",
    rail: "#969eac",
    title: "跑了很久没收敛，被超时保护终止",
    tldr: () =>
      "进程一直活着、也在产出，但超时上限内没有交付结果。超时不是「坏了」，" +
      "是任务可能太大或模型在绕圈。已产出的文件保留在运行目录，可以接着干。",
    factTitle: "终止前发生了什么",
    factBody: () =>
      "心跳一直正常，说明进程没有崩溃；只是没能在时限内收敛出交接结果。" +
      "「基于现状继续」会原样保留已产出的文件，不重复劳动。",
    primary: {
      opt: "推荐 · 差一步就跑完",
      headline: "基于现状继续",
      body: "沿用运行目录和已产出的文件，模型接着收尾，不重复劳动。",
      resume: true,
    },
    secondary: {
      opt: "治本 · 任务确实大",
      headline: "拆小这一棒再跑",
      body: "编辑任务把目标切成多棒，单棒时长远低于超时上限，每棒都有可验收交付。",
      action: "edit",
    },
  },
};

const fallbackMeta: ClassMeta = {
  label: "执行失败",
  heroBackground:
    "radial-gradient(120% 160% at 8% -20%, rgba(150,158,172,0.18), transparent 55%)," +
    "linear-gradient(180deg, #2c3138 0%, #23272d 100%)",
  chipColor: "#c7ccd4",
  chipBorder: "rgba(150,158,172,0.55)",
  chipBackground: "rgba(150,158,172,0.14)",
  rail: "#969eac",
  title: "这一棒执行失败",
  tldr: () =>
    "这次运行没有完成。失败原因如下，运行目录与已产出文件已保留，可以基于现状重试。",
  factTitle: "失败原因",
  factBody: () => "详见下方的错误信息与原始输出留档。",
  primary: {
    opt: "先试这个",
    headline: "基于现状重跑",
    body: "沿用运行目录与已产出文件，接着上一次的位置继续。",
    resume: true,
  },
  secondary: {
    opt: "方向本身错了时",
    headline: "全新重试",
    body: "清空运行目录从零开始。",
    action: "fresh",
  },
};

function normalizeClass(value?: string): FailureClass | null {
  if (classOrder.includes(value as FailureClass)) return value as FailureClass;
  return value === "infra" ? "infra" : null;
}

function formatClock(value: string): string {
  return new Date(value).toLocaleTimeString("zh-CN", {
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
    hour12: false,
  });
}

function formatDuration(started?: string | null, finished?: string | null) {
  if (!started || !finished) return "—";
  const ms = new Date(finished).getTime() - new Date(started).getTime();
  if (!Number.isFinite(ms) || ms < 0) return "—";
  const seconds = Math.round(ms / 1000);
  if (seconds < 60) return `${seconds} 秒`;
  const minutes = Math.floor(seconds / 60);
  const rest = seconds % 60;
  return rest > 0 ? `${minutes} 分 ${rest} 秒` : `${minutes} 分`;
}

function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} 字节`;
  return `${(bytes / 1024).toFixed(1)} KB`;
}

function retryTimeline(events: RunEvent[]): RunEvent[] {
  return events.filter((event) => event.kind === "retry");
}

export function RunFailureCard({
  slug,
  issueId,
  turn,
  run,
  onRetry,
  pending,
  onReassign,
  onEditIssue,
}: {
  slug: string;
  issueId: string;
  turn: Turn;
  run: Run;
  onRetry: (resume: boolean) => void;
  pending: "resume" | "fresh" | null;
  onReassign: () => void;
  onEditIssue: () => void;
}) {
  const meta = normalizeClass(run.failure_class)
    ? classMeta[normalizeClass(run.failure_class) as FailureClass]
    : fallbackMeta;
  const subtype = run.failure_subtype ?? "";
  const excerpt = (run.failure_excerpt ?? "").trim();

  const events = useRunEvents(slug, run.id, false);
  const retries = useMemo(
    () => retryTimeline(events.data?.events ?? []),
    [events.data],
  );
  const artifacts = useIssueArtifacts(slug, issueId);
  const failureArtifacts = (artifacts.data?.artifacts ?? []).filter(
    (artifact) => artifact.kind === "failure" && artifact.run_id === run.id,
  );
  const rawArtifact: Artifact | undefined = failureArtifacts[0];

  const attempts = retries.length + 1;
  const [copied, setCopied] = useState(false);

  async function copyExcerpt() {
    if (!excerpt) return;
    try {
      await navigator.clipboard.writeText(excerpt);
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    } catch {
      setCopied(false);
    }
  }

  function downloadExcerpt() {
    if (rawArtifact) return; // 有留档产物时走产物下载
    if (!excerpt) return;
    const blob = new Blob([excerpt], { type: "text/plain;charset=utf-8" });
    const url = URL.createObjectURL(blob);
    const anchor = document.createElement("a");
    anchor.href = url;
    anchor.download = `run-${run.id.slice(0, 8)}-raw-output.txt`;
    anchor.click();
    URL.revokeObjectURL(url);
  }

  const secondaryAction =
    meta.secondary.action === "edit"
      ? onEditIssue
      : meta.secondary.action === "fresh"
        ? () => onRetry(false)
        : onReassign;

  return (
    <section
      aria-label="执行失败"
      className="overflow-hidden rounded-[16px] border border-line bg-paper"
    >
      {/* hero */}
      <div
        className="px-[22px] pb-[18px] pt-[20px] text-[#e8f1f2]"
        style={{ background: meta.heroBackground }}
      >
        <div className="flex items-start gap-3.5">
          <span
            className="grid h-11 w-11 flex-none place-items-center rounded-[13px] text-[17px] font-bold text-[#10262b]"
            style={{
              background: "linear-gradient(135deg, #b8e0d9, #7fc4ba)",
              boxShadow: "0 0 0 2px rgba(184,224,217,0.35)",
            }}
          >
            {turn.holder_label.slice(0, 1)}
          </span>
          <div className="min-w-0">
            <h3 className="m-0 text-[16px] font-bold tracking-[0.01em]">
              {meta.title}
            </h3>
            <p className="mt-[3px] text-[12.5px] text-[#9fb0bb]">
              第 {turn.position} 棒 · {turn.holder_label} · run_
              {run.id.slice(0, 8)}
            </p>
          </div>
          <div className="ml-auto flex flex-wrap justify-end gap-1.5">
            <span
              className="whitespace-nowrap rounded-full border px-2.5 py-1 text-[11.5px] font-bold"
              style={{
                borderColor: meta.chipBorder,
                color: meta.chipColor,
                background: meta.chipBackground,
              }}
            >
              {meta.label}
              {subtype ? ` · ${subtype}` : ""}
            </span>
            <span className="whitespace-nowrap rounded-full border border-[rgba(184,224,217,0.35)] bg-[rgba(184,224,217,0.08)] px-2.5 py-1 text-[11.5px] font-semibold text-[#cfe6e2]">
              {run.failure_class === "infra"
                ? `已自动重试 ${retries.length}/2 次`
                : "不自动重试"}
            </span>
          </div>
        </div>
        <div className="mt-3.5 flex flex-wrap gap-x-[18px] gap-y-2 border-t border-[rgba(184,224,217,0.14)] pt-3">
          <Metric
            value={formatDuration(run.started_at, run.finished_at)}
            label="运行时长"
          />
          <Metric value={`${attempts} 次`} label="尝试（含自动重试）" />
          <Metric
            value={
              failureArtifacts.length > 0
                ? `${failureArtifacts.length} 个`
                : excerpt
                  ? "内联摘要"
                  : "无"
            }
            label="留档"
          />
          <Metric value={`${run.tool_calls} 次`} label="工具调用" />
        </div>
      </div>

      {/* body */}
      <div className="grid gap-4 px-[22px] pb-5 pt-[18px]">
        <p
          className={`m-0 rounded-[12px] border-l-[3px] px-4 py-[13px] text-[13.5px] font-medium leading-[1.65] ${
            run.failure_class === "infra"
              ? "border-potato bg-teal-soft text-[#17383f]"
              : "border-butter bg-warning-soft text-warning-ink"
          }`}
        >
          {meta.tldr(subtype)}
        </p>

        <SectionDot label="故障定性" color={meta.rail} />
        <div className="grid grid-cols-[4px_1fr] overflow-hidden rounded-[12px] border border-line bg-paper">
          <span style={{ background: meta.rail }} />
          <div className="px-3.5 py-[11px]">
            <h4 className="m-0 mb-1 flex items-center gap-[7px] text-[12.5px] font-bold text-ink">
              <span
                className="grid h-[18px] w-[18px] flex-none place-items-center rounded-[6px] text-[10.5px] font-bold text-white"
                style={{ background: meta.rail }}
              >
                定
              </span>
              {meta.factTitle}
            </h4>
            <p className="m-0 text-[13px] leading-[1.6] text-ink-muted">
              {meta.factBody(subtype)}
            </p>
            {run.error_message ? (
              <p className="mb-0 mt-2 rounded-[8px] bg-paper-deep px-2.5 py-1.5 font-mono text-[11.5px] leading-[1.6] text-ink-muted [overflow-wrap:anywhere]">
                {run.error_message}
              </p>
            ) : null}
          </div>
        </div>

        {retries.length > 0 ? (
          <>
            <SectionDot label="自动重试 · 指数退避" color={meta.rail} />
            <div className="rounded-[12px] border border-line bg-[#fbfdfd] px-4 py-3.5">
              <div className="flex flex-wrap items-center">
                <RetryStep
                  state="fail"
                  title="尝试 1"
                  note={`${formatClock(run.started_at ?? run.created_at)} · ${subtype || "失败"}`}
                />
                {retries.map((event, index) => {
                  const backoff =
                    typeof event.payload?.backoff_seconds === "number"
                      ? event.payload.backoff_seconds
                      : null;
                  return (
                    <span key={event.id} className="contents">
                      <span className="mx-2.5 h-[2px] w-10 flex-none rounded-[2px] bg-[repeating-linear-gradient(90deg,#c9d5d8_0_5px,transparent_5px_9px)]" />
                      <RetryStep
                        state="wait"
                        title={backoff ? `退避 ${backoff}s` : "退避"}
                        note="避免加重故障方压力"
                      />
                      <span className="mx-2.5 h-[2px] w-10 flex-none rounded-[2px] bg-[repeating-linear-gradient(90deg,#c9d5d8_0_5px,transparent_5px_9px)]" />
                      <RetryStep
                        state="fail"
                        title={`尝试 ${index + 2}`}
                        note={`${formatClock(event.created_at)} · ${subtype || "失败"}`}
                      />
                    </span>
                  );
                })}
              </div>
              <p className="mb-0 mt-3 text-[12.5px] leading-[1.7] text-ink-muted">
                自动重试已耗尽（最多 2 次），转为「失败 · 待人工处理」。
                <strong className="text-ink">
                  模型自身的问题不会进入自动重试
                </strong>
                ——重试解决不了犯蠢。
              </p>
            </div>
          </>
        ) : null}

        {excerpt || rawArtifact ? (
          <>
            <SectionDot label="原始输出留档" color={meta.rail} />
            <details className="overflow-hidden rounded-[12px] border border-line bg-paper">
              <summary className="flex cursor-pointer list-none items-center gap-2.5 px-4 py-3 text-[13px] font-semibold text-ink [&::-webkit-details-marker]:hidden">
                模型/进程原始输出（留档）
                <span className="ml-auto text-[11.5px] font-medium text-ink-muted">
                  {rawArtifact
                    ? `${rawArtifact.name} · ${formatBytes(rawArtifact.size_bytes)}`
                    : `${formatBytes(new Blob([excerpt]).size)} · 内联摘要`}
                </span>
              </summary>
              <div className="border-t border-line">
                <div className="flex items-center gap-2 border-b border-line bg-paper-deep px-4 py-[9px]">
                  <span className="font-mono text-[11.5px] text-ink-muted">
                    {rawArtifact
                      ? "已留档为运行产物"
                      : "数据库内联摘要（8KB 截断）"}
                  </span>
                  <span className="flex-1" />
                  {excerpt ? (
                    <button
                      type="button"
                      onClick={copyExcerpt}
                      className="rounded-[8px] border border-line bg-paper px-2.5 py-1 text-[12px] font-semibold text-ink hover:border-potato"
                    >
                      {copied ? "已复制" : "复制"}
                    </button>
                  ) : null}
                  {rawArtifact ? (
                    <a
                      href={downloadURL(slug, "artifacts", rawArtifact.id)}
                      className="rounded-[8px] border border-line bg-paper px-2.5 py-1 text-[12px] font-semibold text-ink hover:border-potato"
                    >
                      下载
                    </a>
                  ) : excerpt ? (
                    <button
                      type="button"
                      onClick={downloadExcerpt}
                      className="rounded-[8px] border border-line bg-paper px-2.5 py-1 text-[12px] font-semibold text-ink hover:border-potato"
                    >
                      下载
                    </button>
                  ) : null}
                </div>
                {excerpt ? (
                  <pre className="m-0 max-h-[240px] overflow-auto whitespace-pre-wrap break-all px-[18px] py-3.5 font-mono text-[12px] leading-[1.75] text-[#33454c]">
                    {excerpt}
                  </pre>
                ) : (
                  <p className="m-0 px-[18px] py-3.5 text-[12.5px] text-ink-muted">
                    摘要为空，完整输出请下载留档文件。
                  </p>
                )}
              </div>
            </details>
          </>
        ) : null}

        <SectionDot label="接下来怎么办" color="var(--color-leaf)" />
        <div className="grid gap-2.5 sm:grid-cols-2">
          <button
            type="button"
            disabled={pending !== null}
            onClick={() => onRetry(meta.primary.resume)}
            className="rounded-[12px] border border-[#cfe4e0] bg-[linear-gradient(160deg,#eef7f5,#f7fbfb)] px-[15px] py-[13px] text-left hover:border-potato disabled:opacity-60"
          >
            <span className="inline-flex items-center gap-1.5 text-[11.5px] font-extrabold tracking-[0.04em] text-potato before:h-2 before:w-2 before:rounded-[3px] before:bg-potato">
              {meta.primary.opt}
            </span>
            <span className="mb-[5px] mt-1.5 block text-[13.5px] font-bold text-[#17383f]">
              {pending === (meta.primary.resume ? "resume" : "fresh")
                ? "正在提交…"
                : meta.primary.headline}
            </span>
            <span className="block text-[12.5px] leading-[1.6] text-ink-muted">
              {meta.primary.body}
            </span>
          </button>
          <button
            type="button"
            disabled={pending !== null}
            onClick={secondaryAction}
            className="rounded-[12px] border border-[#cfe4e0] bg-[linear-gradient(160deg,#eef7f5,#f7fbfb)] px-[15px] py-[13px] text-left hover:border-potato disabled:opacity-60"
          >
            <span className="inline-flex items-center gap-1.5 text-[11.5px] font-extrabold tracking-[0.04em] text-potato before:h-2 before:w-2 before:rounded-[3px] before:bg-potato">
              {meta.secondary.opt}
            </span>
            <span className="mb-[5px] mt-1.5 block text-[13.5px] font-bold text-[#17383f]">
              {meta.secondary.action === "fresh" && pending === "fresh"
                ? "正在提交…"
                : meta.secondary.headline}
            </span>
            <span className="block text-[12.5px] leading-[1.6] text-ink-muted">
              {meta.secondary.body}
            </span>
          </button>
        </div>
      </div>
    </section>
  );
}

function Metric({ value, label }: { value: string; label: string }) {
  return (
    <span className="text-[12px] text-[#9fb0bb]">
      <strong className="block font-[family-name:var(--font-display)] text-[14px] font-bold text-[#eef6f5]">
        {value}
      </strong>
      {label}
    </span>
  );
}

function SectionDot({ label, color }: { label: string; color: string }) {
  return (
    <p className="m-0 flex items-center gap-2.5 text-[11px] font-bold uppercase tracking-[0.14em] text-[#6f838a] after:h-px after:flex-1 after:bg-line">
      <span
        className="h-[7px] w-[7px] rounded-full"
        style={{ background: color }}
      />
      {label}
    </p>
  );
}

function RetryStep({
  state,
  title,
  note,
}: {
  state: "fail" | "wait" | "live";
  title: string;
  note: string;
}) {
  const dot =
    state === "fail"
      ? "bg-[#fbeaea] text-[#a33]"
      : state === "wait"
        ? "bg-[#eef3f4] text-[#7d8f96]"
        : "bg-teal-soft text-ember-strong shadow-[0_0_0_4px_rgba(13,116,128,0.12)]";
  return (
    <span className="flex items-center gap-[9px]">
      <span
        className={`grid h-[26px] w-[26px] flex-none place-items-center rounded-full text-[12px] font-bold ${dot}`}
      >
        {state === "fail" ? "✕" : state === "wait" ? "⏱" : "…"}
      </span>
      <span className="whitespace-nowrap text-[12.5px] font-semibold text-ink">
        {title}
        <small className="block text-[11.5px] font-normal text-[#8296a0]">
          {note}
        </small>
      </span>
    </span>
  );
}
