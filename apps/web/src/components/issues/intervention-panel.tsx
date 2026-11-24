"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useCallback, useId, useState } from "react";
import { ApiError, apiFetch, apiUpload } from "@/lib/api/client";
import type {
  Artifact,
  Attachment,
  IssueDetail,
  Run,
  RunEvent,
  Turn,
} from "@/lib/api/types";
import { useIssueArtifacts } from "@/lib/hooks/platform";
import { useRunEvents } from "@/lib/hooks/workspace-data";
import { DangerConfirmDialog } from "@/components/ui/danger-confirm-dialog";
import { buttonPrimaryClass, buttonSecondaryClass } from "@/components/ui/form";
import {
  FilePreviewDialog,
  fileExtension,
  formatBytes,
  type FilePreviewTarget,
} from "./file-preview";
import { AssignAndSkip } from "./current-turn-panel";

type InterventionPanelProps = {
  slug: string;
  detail: IssueDetail;
  turn: Turn;
  run: Run;
  canRetry: boolean;
  onRefresh: () => void;
};

type StructuredEvent = {
  type?: unknown;
  title?: unknown;
  detail?: unknown;
  duration_ms?: unknown;
  exit_code?: unknown;
};

function Icon({ name }: { name: "pause" | "checkpoint" | "shield" }) {
  const paths = {
    pause: <path d="M8 5v14M16 5v14" />,
    checkpoint: (
      <>
        <path d="M20 13a8 8 0 1 1-2.3-5.7" />
        <path d="M20 4v6h-6" />
        <path d="m9 12 2 2 4-4" />
      </>
    ),
    shield: (
      <>
        <path d="M12 3 5 6v5c0 4.6 2.9 8.1 7 10 4.1-1.9 7-5.4 7-10V6l-7-3Z" />
        <path d="m9 12 2 2 4-4" />
      </>
    ),
  };
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.8"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      {paths[name]}
    </svg>
  );
}

function formatClock(value: string) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "—";
  return date.toLocaleTimeString("zh-CN", {
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
    hour12: false,
  });
}

function formatDuration(value: unknown) {
  if (typeof value !== "number" || !Number.isFinite(value) || value <= 0)
    return "";
  if (value < 1000) return `${Math.round(value)}ms`;
  if (value < 60_000) return `${Math.round(value / 1000)}s`;
  return `${Math.floor(value / 60_000)}m ${Math.round((value % 60_000) / 1000)}s`;
}

function eventPresentation(event: RunEvent) {
  const payload = event.payload as StructuredEvent;
  const structured =
    typeof payload?.type === "string" && typeof payload.title === "string";
  const type = structured ? String(payload.type) : event.kind;
  const title = structured ? String(payload.title) : event.content;
  const detail =
    structured && typeof payload.detail === "string" ? payload.detail : "";
  const duration = structured ? formatDuration(payload.duration_ms) : "";
  const exitCode =
    structured && typeof payload.exit_code === "number"
      ? `exit ${payload.exit_code}`
      : "";
  return {
    title: title.slice(0, 500),
    detail: [detail.slice(0, 500), duration, exitCode]
      .filter(Boolean)
      .join(" · "),
    warning: type === "error" || event.kind === "stderr",
    source: ["lifecycle", "heartbeat", "error", "done"].includes(type)
      ? "平台记录"
      : "运行事件",
  };
}

function isHandoffPayload(content: string) {
  const trimmed = content.trim();
  if (!trimmed.startsWith("{")) return false;
  try {
    const value = JSON.parse(trimmed) as Record<string, unknown>;
    return "delivered" in value || "summary" in value || "next_brief" in value;
  } catch {
    return false;
  }
}

export function InterventionPanel({
  slug,
  detail,
  turn,
  run,
  canRetry,
  onRefresh,
}: InterventionPanelProps) {
  const queryClient = useQueryClient();
  const inputId = useId();
  const artifacts = useIssueArtifacts(slug, detail.issue.id);
  const events = useRunEvents(slug, run.id, false);
  const [diagnosticsOpen, setDiagnosticsOpen] = useState(true);
  const [showAllEvents, setShowAllEvents] = useState(false);
  const [note, setNote] = useState("");
  const [file, setFile] = useState<File | null>(null);
  const [pending, setPending] = useState<"resume" | "fresh" | null>(null);
  const [freshConfirmOpen, setFreshConfirmOpen] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [preview, setPreview] = useState<FilePreviewTarget | null>(null);
  const closePreview = useCallback(() => setPreview(null), []);

  const currentArtifacts = (artifacts.data?.artifacts ?? []).filter(
    (artifact) => artifact.run_id === run.id,
  );
  const timeline = (events.data?.events ?? []).filter(
    (event) => !isHandoffPayload(event.content),
  );
  const visibleEvents = showAllEvents ? timeline : timeline.slice(-8);
  const cancelled = run.status === "cancelled";
  const errorText =
    run.error_message ||
    "平台没有记录到更具体的错误。请展开执行时间线，检查最后的工具调用和系统返回。";
  const accessFailure =
    /BOSS|code\s*3[578]|stoken|登录|授权|IP异常|permission|unauthor/i.test(
      `${run.error_code ?? ""} ${errorText}`,
    );
  const doneCount = detail.turns.filter((item) => item.state === "done").length;

  async function retry(resume: boolean) {
    setPending(resume ? "resume" : "fresh");
    setError(null);
    try {
      if (file) {
        const formData = new FormData();
        formData.append("file", file);
        await apiUpload<Attachment>(
          `/api/workspaces/${encodeURIComponent(slug)}/issues/${encodeURIComponent(detail.issue.id)}/attachments`,
          formData,
        );
        await queryClient.invalidateQueries({
          queryKey: ["attachments", slug, detail.issue.id],
        });
      }
      const updated = await apiFetch<IssueDetail>(
        `/api/workspaces/${encodeURIComponent(slug)}/issues/${encodeURIComponent(detail.issue.id)}/turns/${encodeURIComponent(turn.id)}/retry`,
        { method: "POST", body: { resume, note } },
      );
      queryClient.setQueryData(["issue", slug, detail.issue.id], updated);
      await queryClient.invalidateQueries({ queryKey: ["issues", slug] });
      setFile(null);
      setNote("");
      if (!resume) setFreshConfirmOpen(false);
    } catch (cause) {
      if (cause instanceof ApiError && cause.code === "turn_state_changed") {
        setError("有人先处理了这一棒，页面已重新加载最新状态。");
        onRefresh();
      } else {
        setError(
          cause instanceof ApiError ? cause.message : "处理失败，请重试。",
        );
      }
    } finally {
      setPending(null);
    }
  }

  const steps = [
    {
      name: "承接人与运行",
      meta: run.runtime_name || "运行时已分配",
      status: "done",
      mark: "✓",
    },
    {
      name: "本棒执行",
      meta: cancelled ? "运行已取消" : "执行停止 · 等待处理",
      status: "paused",
      mark: "Ⅱ",
    },
    { name: "提交交付", meta: "本次未提交交接", status: "", mark: "3" },
    { name: "人工验收", meta: "等待有效交付", status: "", mark: "4" },
  ];

  return (
    <div className="ip-shell">
      <div className="ip-heading">
        <div>
          <p className="ip-eyebrow">人工介入 · 就地接管</p>
          <h2>
            {accessFailure
              ? "登录或访问受限，需要你处理"
              : "这次执行停在这里，现场还在"}
          </h2>
          <p>
            {cancelled
              ? "这次运行已取消。"
              : "这次运行没有完成，智能体已停止执行。"}{" "}
            先根据真实诊断处理问题，再补充说明继续；已有产物、日志和交接记录不会因此删除。
          </p>
        </div>
        <div className="ip-pause-seal">
          <Icon name="pause" />
          <span>{cancelled ? "已取消 · 等待处理" : "执行已停止 · 等待你"}</span>
        </div>
      </div>

      <div className="ip-live-state" aria-label="当前完整运行状态">
        <div className="ip-live-item">
          <span>当前回合</span>
          <strong>
            <i className="ip-state-dot" />第 {turn.position} 棒 · 等待处理
          </strong>
        </div>
        <div className="ip-live-item">
          <span>处理方式</span>
          <strong>人工补充 · 自主决定</strong>
        </div>
        <div className="ip-live-item">
          <span>已完成进度</span>
          <strong>
            {doneCount} / {detail.turns.length} 棒已完成
          </strong>
        </div>
        <div className="ip-live-item">
          <span>运行现场</span>
          <strong>{currentArtifacts.length} 个产物 · 请求续跑恢复</strong>
        </div>
      </div>

      <div className="ip-a-grid">
        <div>
          <section className="ip-panel">
            <div className="ip-panel-title">
              <h3>保留的执行现场</h3>
              <span>真实运行记录</span>
            </div>
            <div className="ip-checkpoint">
              <div className="ip-checkpoint-head">
                <Icon name="checkpoint" />
                <span>从上次结果继续，而不是盲目重做</span>
              </div>
              <p>
                续跑会携带上次错误、日志尾部、已归档产物清单和你的补充说明，并请求运行时恢复上次文件。它不是业务断点协议；具体已完成的步骤以日志和文件为准。
              </p>
              <div className="ip-checkpoint-path">
                run {run.id} <span>→</span> attempt {run.attempt} <span>→</span>{" "}
                <strong>retry / resume</strong>
              </div>
            </div>
          </section>

          <section className="ip-diagnostics">
            <button
              className="ip-diagnostic-toggle"
              type="button"
              aria-expanded={diagnosticsOpen}
              aria-controls={`${inputId}-diagnostics`}
              onClick={() => setDiagnosticsOpen((value) => !value)}
            >
              <span>为什么停了？查看诊断与原始错误</span>
              <span>{diagnosticsOpen ? "收起 −" : "展开 +"}</span>
            </button>
            {diagnosticsOpen ? (
              <div className="ip-diagnostic-body" id={`${inputId}-diagnostics`}>
                <div className="ip-error-chain">
                  <strong>
                    运行记录中的原始错误
                    {run.error_code ? ` · ${run.error_code}` : ""}
                  </strong>
                  <span>
                    以下是平台保存的错误信息，不代表平台已经复跑或验证第三方服务。
                  </span>
                  <code>{errorText}</code>
                </div>
                <div className="ip-risk-note">
                  <strong>
                    {accessFailure
                      ? "登录恢复不等于解除平台风控。"
                      : "先修复环境，再决定是否续跑。"}
                  </strong>{" "}
                  {accessFailure
                    ? "请通过服务官方渠道处理登录或授权；出现 IP 异常时应停止重试并检查平台限制。系统不会生成虚假二维码，也不会绕过安全校验。可改用官方导出或其他合规来源。"
                    : "如果是临时网络、权限或配置问题，处理后可直接续跑；如果方向已经偏离，请在补充说明里明确新的要求。"}
                </div>
              </div>
            ) : null}
          </section>
        </div>

        <aside className="ip-panel ip-auth-card">
          <div className="ip-connector">
            <span className="ip-connector-mark">IN</span>
            <div>
              <strong>人工接管</strong>
              <span>真实操作 · 非模拟授权</span>
            </div>
          </div>
          <h3>补充信息，从上次结果继续</h3>
          <p>
            {accessFailure
              ? "如果外部登录或访问问题已处理，可以告诉智能体现在如何继续；也可以改用合规的替代数据。"
              : "告诉智能体哪里需要调整、哪些故障已经解决。它会收到这段说明和上次运行证据。"}
          </p>
          <div className="ip-auth-resume">
            继续后：优先沿用上次运行文件，不主动清空已有结果；实际文件恢复由认领任务的运行时执行。
          </div>
          {canRetry ? (
            <>
              <div className="ip-manual-box">
                <label htmlFor={`${inputId}-note`}>
                  补充说明（最多 500 字，原样带入续跑提示词）
                </label>
                <textarea
                  id={`${inputId}-note`}
                  value={note}
                  maxLength={500}
                  rows={4}
                  onChange={(event) => setNote(event.target.value)}
                  placeholder="例如：已在官方渠道完成登录，请从已有产物继续；不要再重复抓取列表。"
                />
                <label htmlFor={`${inputId}-file`}>
                  补充材料（可选，单个文件最大 25 MiB）
                </label>
                <input
                  id={`${inputId}-file`}
                  type="file"
                  onChange={(event) => setFile(event.target.files?.[0] ?? null)}
                />
                <div className="ip-manual-file">
                  {file ? file.name : "尚未选择文件"}
                </div>
                <p className="mt-2 text-[10px] leading-relaxed text-ink-muted">
                  附件用于任务留档，不会自动写入模型运行目录；需要模型采用的信息请写入上方说明。
                </p>
              </div>
              <div className="ip-actions">
                <button
                  type="button"
                  className={buttonPrimaryClass}
                  disabled={pending !== null}
                  onClick={() => void retry(true)}
                >
                  {pending === "resume" ? "正在提交并续跑…" : "处理后继续"}
                </button>
                <button
                  type="button"
                  className={buttonSecondaryClass}
                  disabled={pending !== null}
                  onClick={() => {
                    setError(null);
                    setFreshConfirmOpen(true);
                  }}
                >
                  全新重试
                </button>
              </div>
              {error && !freshConfirmOpen ? (
                <p className="ip-form-error" role="alert">
                  {error}
                </p>
              ) : null}
            </>
          ) : (
            <p className="ip-auth-resume">
              只有任务创建者或管理员可以处理并重试这一棒。
            </p>
          )}
          <div className="ip-secondary-actions">
            <button
              className="ip-text-button"
              type="button"
              onClick={() => setDiagnosticsOpen((value) => !value)}
            >
              {diagnosticsOpen ? "收起诊断" : "查看诊断"}
            </button>
            <button
              className="ip-text-button"
              type="button"
              onClick={() =>
                document
                  .getElementById("issue-artifacts")
                  ?.scrollIntoView({ behavior: "smooth", block: "start" })
              }
            >
              管理人工附件
            </button>
          </div>
          <div className="ip-security-note">
            <Icon name="shield" />
            <span>
              凭据应留在官方连接器中，不要写进补充说明、日志或交接包。当前项目尚未接入
              BOSS 官方授权连接器。
            </span>
          </div>
        </aside>
      </div>

      <section className="ip-panel ip-progress-panel">
        <div className="ip-panel-title">
          <h3>保留现场，再决定如何继续</h3>
          <span>
            第 {turn.position} 棒 / 共 {detail.turns.length} 棒
          </span>
        </div>
        <div className="ip-progress">
          {steps.map((step) => (
            <div className={`ip-progress-step ${step.status}`} key={step.name}>
              <span className="ip-progress-index">{step.mark}</span>
              <strong>{step.name}</strong>
              <span>{step.meta}</span>
            </div>
          ))}
        </div>
      </section>

      <section className="ip-panel ip-artifacts-panel">
        <div className="ip-panel-title">
          <h3>已保留的产物与日志</h3>
          <span>{currentArtifacts.length} 个文件 · 点击即可预览</span>
        </div>
        {artifacts.isPending ? (
          <p className="ip-empty-state">正在读取本次运行产物…</p>
        ) : currentArtifacts.length === 0 ? (
          <p className="ip-empty-state">
            本次运行没有已归档产物。运行文件会在续跑时由运行时尝试恢复。
          </p>
        ) : (
          <div className="ip-artifact-list">
            {currentArtifacts.map((artifact: Artifact) => (
              <div className="ip-artifact" key={artifact.id}>
                <span className="ip-file-mark">
                  {fileExtension(artifact.name).slice(0, 5).toUpperCase()}
                </span>
                <div className="ip-artifact-copy">
                  <strong title={artifact.name}>{artifact.name}</strong>
                  <span>
                    {artifact.kind} · 平台归档 ·{" "}
                    {formatBytes(artifact.size_bytes)}
                  </span>
                </div>
                <button
                  className="ip-preview-button"
                  type="button"
                  aria-label={`预览 ${artifact.name}`}
                  onClick={() =>
                    setPreview({ source: "artifacts", file: artifact })
                  }
                >
                  预览
                </button>
              </div>
            ))}
          </div>
        )}
        <p className="ip-preview-note">
          产物存在不等于内容正确；模型自报、运行事件和平台归档会明确区分。
        </p>
      </section>

      <section className="ip-panel ip-live-log">
        <div className="ip-panel-title">
          <h3>执行时间线</h3>
          <span>工具 · 结果 · 耗时 · 来源</span>
        </div>
        {events.isPending ? (
          <p className="ip-empty-state">正在读取运行事件…</p>
        ) : events.isError ? (
          <p className="ip-empty-state" role="alert">
            运行事件读取失败，请稍后重新加载页面。
          </p>
        ) : timeline.length === 0 ? (
          <p className="ip-empty-state">
            这次运行没有留下事件。原始错误仍保留在上方诊断中。
          </p>
        ) : (
          <div className="ip-log-list">
            {visibleEvents.map((event) => {
              const item = eventPresentation(event);
              return (
                <div className="ip-log-event" key={event.id}>
                  <time className="ip-log-time">
                    {formatClock(event.created_at)}
                  </time>
                  <i
                    className={`ip-log-marker ${item.warning ? "warn" : "ok"}`}
                  />
                  <div className="ip-log-copy">
                    <strong>{item.title}</strong>
                    {item.detail ? <span>{item.detail}</span> : null}
                  </div>
                  <span className="ip-log-source">{item.source}</span>
                </div>
              );
            })}
          </div>
        )}
        {timeline.length > 8 ? (
          <button
            className="ip-text-button mt-2"
            type="button"
            onClick={() => setShowAllEvents((value) => !value)}
          >
            {showAllEvents
              ? "只看最近 8 条"
              : `查看全部 ${timeline.length} 条事件`}
          </button>
        ) : null}
      </section>

      <details className="mt-3 text-[12px] text-ink-muted">
        <summary className="cursor-pointer py-2 font-semibold">
          其他处理：改派承接人或跳过这一棒
        </summary>
        <div className="rounded-[12px] bg-paper-raised p-4">
          <AssignAndSkip
            slug={slug}
            detail={detail}
            turn={turn}
            onRefresh={onRefresh}
          />
        </div>
      </details>

      <DangerConfirmDialog
        open={freshConfirmOpen}
        icon="retry"
        title="清空本次运行目录并重试？"
        description="智能体将从零开始，不会沿用上次生成的文件和上下文。"
        targetTitle={`第 ${turn.position} 棒 · ${run.id}`}
        targetMeta={`${run.runtime_name || "运行时已分配"} · 第 ${run.attempt} 次尝试`}
        impacts={[
          "本次运行目录会被清空，未归档文件无法恢复。",
          "智能体从空目录重新执行这一棒。",
          "补充说明会作为新的要求带入本次重试。",
        ]}
        retained={[
          "历史运行日志、人工附件与已归档交付物。",
          "任务、评论和此前的交接记录。",
        ]}
        alternative={
          <>
            <strong className="font-semibold text-ink">
              只想修正上次结果？
            </strong>
            取消后选择「处理后继续」，保留现有文件并补充修改要求。
          </>
        }
        acknowledgeLabel="我了解：本次运行目录将被清空，未归档文件无法恢复。"
        footnote="勾选后才能重试"
        confirmLabel="清空运行目录并重试"
        pending={pending === "fresh"}
        error={error}
        onCancel={() => {
          setFreshConfirmOpen(false);
          setError(null);
        }}
        onConfirm={() => void retry(false)}
      />

      <FilePreviewDialog slug={slug} target={preview} onClose={closePreview} />
    </div>
  );
}
