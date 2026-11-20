"use client";

import { API_BASE_URL } from "@/lib/api/client";
import type { IssueDetail } from "@/lib/api/types";
import { useIssueArtifacts, useRunCitations } from "@/lib/hooks/platform";
import { formatDateTime } from "@/lib/issues";
import { FileTypeIcon } from "./handoff-contract";

const statusStyle: Record<
  string,
  { label: string; className: string; dot: string }
> = {
  queued: {
    label: "正在启动",
    className: "bg-teal-soft text-ember-strong",
    dot: "bg-ember",
  },
  running: {
    label: "运行中",
    className: "bg-teal-soft text-ember-strong",
    dot: "bg-ember",
  },
  succeeded: {
    label: "运行成功",
    className: "bg-success-soft text-leaf",
    dot: "bg-[#55ad88]",
  },
  failed: {
    label: "运行失败",
    className: "bg-danger-soft text-danger",
    dot: "bg-[#e47a71]",
  },
  cancelled: {
    label: "已取消",
    className: "bg-paper-deep text-ink-muted",
    dot: "bg-[#82959b]",
  },
};

function formatBytes(value: number) {
  if (value < 1024) return `${value} B`;
  if (value < 1024 * 1024) return `${(value / 1024).toFixed(1)} KiB`;
  return `${(value / (1024 * 1024)).toFixed(1)} MiB`;
}

export function RunCard({
  detail,
  onViewLog,
  runtimeHint,
}: {
  detail: IssueDetail;
  onViewLog: () => void;
  runtimeHint?: {
    label: string;
    runtimeName: string;
    sandbox: string;
    note: string;
  } | null;
}) {
  const run = detail.latest_run;
  const style = run ? (statusStyle[run.status] ?? statusStyle.queued) : null;

  return (
    <section
      aria-labelledby="run-title"
      className="overflow-hidden rounded-[18px] bg-paper-raised"
    >
      <div className="flex items-center justify-between gap-3 px-[18px] pb-2.5 pt-[17px]">
        <h2 id="run-title" className="text-base font-semibold">
          运行
        </h2>
        {style ? (
          <span
            className={`inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-[13px] font-medium ${style.className}`}
          >
            <span className={`h-[7px] w-[7px] rounded-full ${style.dot}`} />
            {style.label}
          </span>
        ) : runtimeHint ? (
          <span className="inline-flex items-center gap-1.5 rounded-full bg-warning-soft px-2.5 py-1 text-[13px] font-medium text-warning-ink">
            <span className="h-[7px] w-[7px] rounded-full bg-butter" />
            {runtimeHint.label}
          </span>
        ) : (
          <span className="rounded-full bg-paper-deep px-2.5 py-1 text-[13px] text-ink-muted">
            没有运行
          </span>
        )}
      </div>
      <div className="px-[18px] pb-[18px]">
        {run ? (
          <>
            <div className="flex items-baseline justify-between gap-3">
              <span className="text-[15px] font-semibold">
                {run.runtime_name || "Mock Runner"}
              </span>
              <span className="text-[13px] text-ink-muted">
                第 {run.attempt} / {run.max_attempts} 次
              </span>
            </div>
            <p className="mt-1 break-words text-[13px] text-ink-muted">
              run_{run.id.slice(0, 8)} ·{" "}
              {run.sandbox_kind === "container"
                ? `容器 · ${run.sandbox_ref || "node:22-alpine"}`
                : "宿主直接执行"}
            </p>
            <dl className="mt-4 grid grid-cols-[64px_minmax(0,1fr)] gap-x-3 gap-y-2.5 text-[13px]">
              <dt className="text-ink-muted">运行时</dt>
              <dd className="break-words">
                {run.runtime_name || "Mock Runner"}
              </dd>
              <dt className="text-ink-muted">沙箱</dt>
              <dd className="break-words">
                {run.sandbox_kind === "container"
                  ? run.sandbox_ref || "node:22-alpine"
                  : "无"}
              </dd>
              <dt className="text-ink-muted">开始</dt>
              <dd>{formatDateTime(run.started_at)}</dd>
              <dt className="text-ink-muted">结束</dt>
              <dd>{formatDateTime(run.finished_at)}</dd>
              {run.failure_class ? (
                <>
                  <dt className="text-ink-muted">错误分类</dt>
                  <dd className="break-words">
                    {run.failure_class === "infra"
                      ? "基础设施故障"
                      : run.failure_class === "parse"
                        ? "结果解析失败"
                        : run.failure_class === "timeout"
                          ? "超时"
                          : "进程退出"}
                    {run.failure_subtype ? ` · ${run.failure_subtype}` : ""}
                  </dd>
                </>
              ) : null}
            </dl>
            {run.error_message ? (
              <p className="mt-3 rounded-[10px] bg-danger-soft px-3 py-2.5 text-[13px] leading-relaxed text-danger">
                {run.error_message}
              </p>
            ) : null}
            <button
              type="button"
              onClick={onViewLog}
              className="mt-3 inline-flex min-h-9 w-full items-center justify-center rounded-[10px] bg-paper-deep px-3 py-2 text-[13px] font-semibold hover:bg-line"
            >
              查看完整日志
            </button>
          </>
        ) : runtimeHint ? (
          <>
            <dl className="grid grid-cols-[64px_minmax(0,1fr)] gap-x-3 gap-y-2.5 text-[13px]">
              <dt className="text-ink-muted">运行时</dt>
              <dd className="break-words">{runtimeHint.runtimeName}</dd>
              <dt className="text-ink-muted">沙箱</dt>
              <dd className="break-words">{runtimeHint.sandbox}</dd>
              <dt className="text-ink-muted">租约</dt>
              <dd>尚未分配</dd>
            </dl>
            <p className="mt-3 text-[13px] leading-relaxed text-ink-muted">
              {runtimeHint.note}
            </p>
          </>
        ) : (
          <p className="text-sm leading-relaxed text-ink-muted">
            这个回合还没有运行记录。智能体开始执行后，状态、沙箱和日志会出现在这里。
          </p>
        )}
      </div>
    </section>
  );
}

export function ArtifactsCard({
  slug,
  detail,
  onViewArtifacts,
}: {
  slug: string;
  detail: IssueDetail;
  onViewArtifacts: () => void;
}) {
  const artifacts = useIssueArtifacts(slug, detail.issue.id);
  const items = artifacts.data?.artifacts ?? [];

  return (
    <section
      aria-labelledby="artifacts-title"
      className="overflow-hidden rounded-[18px] bg-paper-raised"
    >
      <div className="flex items-center justify-between gap-3 px-[18px] pb-2.5 pt-[17px]">
        <h2 id="artifacts-title" className="text-base font-semibold">
          产物
        </h2>
        <span className="text-[13px] text-ink-muted">{items.length} 个</span>
      </div>
      <div className="px-[18px] pb-[18px]">
        {items.length === 0 ? (
          <p className="text-sm leading-relaxed text-ink-muted">
            这次运行还没有产物。Diff 和文件会在运行结束时归档。
          </p>
        ) : (
          <div className="flex flex-col gap-2">
            {items.slice(0, 6).map((artifact) => (
              <a
                key={artifact.id}
                href={`${API_BASE_URL}/api/workspaces/${encodeURIComponent(slug)}/artifacts/${encodeURIComponent(artifact.id)}/download`}
                className="flex items-center gap-2.5 rounded-[10px] bg-[#f1f5f6] p-2.5 transition-colors hover:bg-teal-soft"
              >
                <FileTypeIcon name={artifact.name} small />
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-[13px] font-semibold">
                    {artifact.name}
                  </span>
                  <span className="mt-0.5 block text-[12px] text-ink-muted">
                    {artifact.kind} · {formatBytes(artifact.size_bytes)}
                  </span>
                </span>
                <span className="text-[13px] text-ink-muted">↓</span>
              </a>
            ))}
          </div>
        )}
      </div>
      <button
        type="button"
        onClick={onViewArtifacts}
        className="flex w-full items-center justify-between gap-2 bg-[#f1f5f6] px-[18px] py-3 text-[13px] font-medium text-ember-strong hover:bg-teal-soft"
      >
        <span>产物与附件</span>
        <span>打开 →</span>
      </button>
    </section>
  );
}

export function MemoryCard({
  slug,
  detail,
}: {
  slug: string;
  detail: IssueDetail;
}) {
  const citations = useRunCitations(slug, detail.latest_run?.id);
  const items = citations.data?.citations ?? [];

  return (
    <section
      aria-labelledby="memory-title"
      className="overflow-hidden rounded-[18px] bg-paper-raised"
    >
      <div className="flex items-center justify-between gap-3 px-[18px] pb-1 pt-[17px]">
        <h2 id="memory-title" className="text-base font-semibold">
          引用记忆
        </h2>
        <span className="text-[13px] text-ink-muted">{items.length} 条</span>
      </div>
      <div className="px-[18px] pb-[18px]">
        {items.length === 0 ? (
          <p className="mt-2 text-sm leading-relaxed text-ink-muted">
            本次运行没有引用团队记忆。后续运行会按标题与交接自动检索。
          </p>
        ) : (
          <ul>
            {items.slice(0, 4).map((citation) => (
              <li
                key={`${citation.entry_id}-${citation.chunk_id}`}
                className="flex gap-2.5 border-t border-line py-2.5 first:border-t-0"
              >
                <span className="text-[12px] font-semibold leading-[22px] text-ember-strong">
                  {citation.label}
                </span>
                <span className="min-w-0">
                  <span className="block truncate text-[13px] font-semibold">
                    {citation.title}
                  </span>
                  <span className="mt-0.5 block text-[12px] text-ink-muted">
                    相关度 {citation.score.toFixed(2)} ·{" "}
                    {citation.cited ? "本棒引用" : "已带入"}
                  </span>
                </span>
              </li>
            ))}
          </ul>
        )}
      </div>
      <a
        href={`/w/${slug}/knowledge`}
        className="flex items-center justify-between gap-2 bg-[#f1f5f6] px-[18px] py-3 text-[13px] font-medium text-ember-strong hover:bg-teal-soft"
      >
        <span>在团队记忆中查看</span>
        <span>→</span>
      </a>
    </section>
  );
}
