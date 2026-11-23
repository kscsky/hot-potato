"use client";

import { useState } from "react";
import type { Artifact, Handoff } from "@/lib/api/types";
import { formatDateTime } from "@/lib/issues";
import { useIssueArtifacts } from "@/lib/hooks/platform";
import { buttonPrimaryClass, buttonSecondaryClass } from "@/components/ui/form";
import {
  ArtifactRow,
  CheckRow,
  FileTypeIcon,
  formatFileSize,
} from "./handoff-contract";
import { SectionLabel } from "./handoff-summary";
import {
  downloadURL,
  FilePreviewDialog,
  type FilePreviewTarget,
} from "./file-preview";

type AcceptanceWizardProps = {
  handoff: Handoff;
  slug: string;
  issueId: string;
  position: number;
  isLastTurn: boolean;
  hasRepository: boolean;
  canApprove: boolean;
  confirming: boolean;
  approving: boolean;
  acceptingCode: boolean;
  promoting?: boolean;
  onStartApproval: () => void;
  onCancelApproval: () => void;
  onApprove: () => void;
  onAcceptCode: () => void;
  onViewDiff: () => void;
  onPromoteArtifact?: (path: string) => void;
};

const steps = ["交付物", "检查", "验收决定"];
const EVIDENCE_KINDS = new Set(["evidence", "log", "record"]);

function DecisionBadge({
  accepted,
  unavailable = false,
}: {
  accepted: boolean;
  unavailable?: boolean;
}) {
  return (
    <span
      className={`shrink-0 rounded-full px-2.5 py-1 text-[11px] font-semibold ${
        unavailable
          ? "bg-paper-deep text-ink-muted"
          : accepted
            ? "bg-success-soft text-leaf"
            : "bg-warning-soft text-warning-ink"
      }`}
    >
      {unavailable ? "不适用" : accepted ? "已接受" : "待验收"}
    </span>
  );
}

export function AcceptanceWizard({
  handoff,
  slug,
  issueId,
  position,
  isLastTurn,
  hasRepository,
  canApprove,
  confirming,
  approving,
  acceptingCode,
  promoting = false,
  onStartApproval,
  onCancelApproval,
  onApprove,
  onAcceptCode,
  onViewDiff,
  onPromoteArtifact,
}: AcceptanceWizardProps) {
  const [step, setStep] = useState(1);
  const [preview, setPreview] = useState<FilePreviewTarget | null>(null);
  const runArtifacts = useIssueArtifacts(slug, issueId);
  const archivedByPath = new Map<string, Artifact>();
  for (const item of runArtifacts.data?.artifacts ?? []) {
    if (item.kind === "file" && !archivedByPath.has(item.name)) {
      archivedByPath.set(item.name, item);
    }
  }
  const artifactFile = (path?: string): Artifact | null | undefined => {
    if (!path) return undefined;
    if (runArtifacts.isPending) return undefined;
    return archivedByPath.get(path) ?? null;
  };
  const artifacts = handoff.contract?.artifacts ?? [];
  const processFiles = handoff.contract?.process_files ?? [];
  const reclassifiedCount = processFiles.filter(
    (file) => file.reclassified,
  ).length;
  const checks = handoff.contract?.checks ?? [];
  const machineChecks = checks.filter(
    (check) => (check.authority ?? "self") !== "self",
  );
  const selfChecks = checks.filter(
    (check) => (check.authority ?? "self") === "self",
  );
  const verifiedCount = artifacts.filter(
    (artifact) => artifact.verified,
  ).length;
  const missingArtifacts = artifacts.length - verifiedCount;
  const machinePassCount = machineChecks.filter(
    (check) => check.status === "pass",
  ).length;
  const handoffAccepted = Boolean(handoff.accepted_at);
  const codeAccepted = Boolean(handoff.code_accepted_at);
  const deliverableArtifacts = artifacts.filter(
    (artifact) => !EVIDENCE_KINDS.has(artifact.kind ?? ""),
  );
  const evidenceArtifacts = artifacts.filter((artifact) =>
    EVIDENCE_KINDS.has(artifact.kind ?? ""),
  );
  const groups = [
    {
      title: `交付文件 · ${deliverableArtifacts.length}`,
      items: deliverableArtifacts,
    },
    {
      title: `证据与过程记录 · ${evidenceArtifacts.length}`,
      items: evidenceArtifacts,
    },
  ].filter((group) => group.items.length > 0);

  const stepNotes = [
    "模型负责声明交付物，daemon 在运行目录实测文件是否存在并计算哈希；声明不等于机器核验通过。点「预览」直接查看文件内容。",
    "只有带 daemon 或 reviewer 来源的记录才进入平台/人工核验；模型自检单独保留，不混算通过率。",
    "可以先接受代码再批准交接；也可以只批准交接，让路线继续，代码仍等待 PR 或人工合并。",
  ];

  function renderArtifact(artifact: (typeof artifacts)[number]) {
    const file = artifactFile(artifact.path);
    return (
      <div
        key={artifact.path}
        className="min-w-0 border-t border-[#f0f4f5] first:border-t-0"
      >
        <ArtifactRow
          artifact={artifact}
          file={file}
          onPreview={(target) =>
            setPreview({ source: "artifacts", file: target })
          }
          downloadHref={
            file ? downloadURL(slug, "artifacts", file.id) : undefined
          }
        />
      </div>
    );
  }

  function renderProcessFile(file: (typeof processFiles)[number]) {
    const archived = artifactFile(file.path);
    return (
      <div
        key={file.path}
        className="flex items-center gap-3 border-t border-[#f0f4f5] px-4 py-2 first:border-t-0"
      >
        <FileTypeIcon name={file.path} small />
        <div className="min-w-0 flex-1">
          <p className="break-all font-mono text-[12.5px] font-semibold text-[#24424a]">
            {file.path}
          </p>
          <p className="mt-0.5 text-[11.5px] text-ink-muted">
            {file.size ? `${formatFileSize(file.size)} · ` : ""}
            留档不验收
            {file.reclassified ? " · 自动归入" : ""}
            {file.description ? ` · ${file.description}` : ""}
          </p>
        </div>
        <span className="flex shrink-0 items-center gap-1.5">
          {canApprove && !handoffAccepted && onPromoteArtifact ? (
            <button
              type="button"
              className="inline-flex items-center rounded-[8px] border border-[#e6d193] bg-paper-raised px-2.5 py-1 text-[11.5px] font-semibold text-[#6b5518] hover:bg-[#fdf6e5] disabled:opacity-50"
              disabled={promoting}
              title="归类有误时人工覆盖：提升后计入交付物清单与机器核验"
              onClick={() => onPromoteArtifact(file.path)}
            >
              提为交付物
            </button>
          ) : null}
          {archived ? (
            <>
              <button
                type="button"
                className="inline-flex items-center rounded-[8px] bg-ember px-2.5 py-1 text-[11.5px] font-semibold text-white hover:opacity-90"
                onClick={() =>
                  setPreview({ source: "artifacts", file: archived })
                }
              >
                预览
              </button>
              <a
                href={downloadURL(slug, "artifacts", archived.id)}
                download={archived.name}
                className="inline-flex items-center rounded-[8px] border border-line bg-paper-raised px-2.5 py-1 text-[11.5px] font-semibold text-ink hover:bg-paper-deep"
              >
                下载
              </a>
            </>
          ) : null}
        </span>
      </div>
    );
  }

  return (
    <section
      aria-labelledby="acceptance-wizard-title"
      className="mt-5 grid gap-2.5"
    >
      <SectionLabel title={`验收 · 第 ${step} 步 / 共 3 步`} />
      <h2 id="acceptance-wizard-title" className="sr-only">
        交接验收
      </h2>

      <div className="overflow-hidden rounded-[14px] border border-[#dfe8e9] bg-paper-raised">
        <div className="flex flex-wrap items-center gap-3 border-b border-[#e4ebec] bg-[linear-gradient(90deg,#f0f6f5,#fafcf9)] px-4 py-3">
          <ol
            aria-label="验收步骤"
            className="flex flex-wrap items-center gap-1.5"
          >
            {steps.map((label, index) => {
              const itemStep = index + 1;
              const active = step === itemStep;
              return (
                <li key={label} className="flex items-center gap-1.5">
                  {index > 0 ? (
                    <span
                      aria-hidden="true"
                      className="text-[12px] text-[#b7c5c8]"
                    >
                      →
                    </span>
                  ) : null}
                  <button
                    type="button"
                    aria-current={active ? "step" : undefined}
                    onClick={() => setStep(itemStep)}
                    className={`inline-flex items-center gap-1.5 rounded-full px-3 py-1 text-[12px] font-semibold transition-colors ${
                      active
                        ? "bg-slate text-[#eef6f5]"
                        : "bg-[#eef3f4] text-[#7d8f96] hover:text-ink"
                    }`}
                  >
                    <span
                      aria-hidden="true"
                      className={`grid h-[17px] w-[17px] place-items-center rounded-full text-[10.5px] font-extrabold ${
                        active ? "bg-white/25" : "bg-[#d8e2e4] text-[#5d7077]"
                      }`}
                    >
                      {itemStep}
                    </span>
                    {label}
                  </button>
                </li>
              );
            })}
          </ol>
          {artifacts.length > 0 ? (
            <span
              className={`ml-auto rounded-full border px-2.5 py-1 text-[11.5px] font-extrabold ${
                missingArtifacts > 0
                  ? "border-[#eec0ba] bg-danger-soft text-danger"
                  : "border-[#bfe0cf] bg-success-soft text-leaf"
              }`}
            >
              机器核验 {verifiedCount} / {artifacts.length}
            </span>
          ) : null}
        </div>

        <p className="border-b border-[#edf2f3] bg-[#fbfdfd] px-4 py-2.5 text-[12px] leading-[1.6] text-[#6f838a]">
          {stepNotes[step - 1]}
        </p>

        <div className="min-h-[200px]">
          {step === 1 ? (
            <div>
              {reclassifiedCount > 0 ? (
                <div className="mx-4 mt-3 flex items-start gap-2.5 rounded-[10px] border border-[#eedfae] bg-[#fdf6e5] px-3.5 py-2.5 text-[12.5px] leading-[1.65] text-[#6b5518]">
                  <span
                    aria-hidden="true"
                    className="mt-0.5 grid h-[17px] w-[17px] shrink-0 place-items-center rounded-full bg-[#e8b93c] text-[11px] font-bold text-white"
                  >
                    !
                  </span>
                  <p>
                    <strong>
                      模型申报了 {artifacts.length + reclassifiedCount}{" "}
                      个交付物，其中 {reclassifiedCount}{" "}
                      个按规则自动归入过程文件。
                    </strong>
                    交付物是给人看的最终结果；脚本、中间数据和日志是得出结论的过程，平台留档但不参与验收。
                  </p>
                </div>
              ) : null}
              {groups.length > 0 ? (
                groups.map((group) => (
                  <div key={group.title}>
                    <p className="px-4 pt-3 pb-1 text-[11px] font-bold tracking-[0.1em] text-[#8296a0] uppercase">
                      {group.title}
                    </p>
                    <div>{group.items.map(renderArtifact)}</div>
                  </div>
                ))
              ) : (
                <p className="m-4 rounded-[10px] bg-paper-deep px-4 py-5 text-[13px] leading-relaxed text-ink-muted">
                  这一棒没有声明结构化交付物。请结合交付摘要、运行日志和页面底部的实际附件验收。
                </p>
              )}
              {processFiles.length > 0 ? (
                <details className="mx-4 mt-2 rounded-[10px] border border-dashed border-[#cddadd] bg-[#fafcfc]">
                  <summary className="flex cursor-pointer list-none items-center gap-2 px-3.5 py-2.5 text-[12.5px] font-semibold text-[#173b42] [&::-webkit-details-marker]:hidden">
                    <span aria-hidden="true" className="text-[#8296a0]">
                      ▸
                    </span>
                    过程文件 · {processFiles.length} 个
                    <span className="font-normal text-ink-muted">
                      脚本与中间数据，全部留档可查，不影响验收
                    </span>
                  </summary>
                  <div className="pb-1">
                    {processFiles.map(renderProcessFile)}
                  </div>
                </details>
              ) : null}
              <div className="mx-4 mt-2 mb-3 rounded-[9px] bg-[#e9eeef] px-3 py-2.5 text-[12px] leading-[1.65] text-[#586b72]">
                {missingArtifacts > 0
                  ? `有 ${missingArtifacts} 项声明文件缺失，不能批准交接；可以退回并保留当前产物继续修正。`
                  : "文件存在性与哈希由 daemon 核验；超过 256MB 的文件会明确标记为跳过哈希，不代表完整性已验证。"}
                过程文件归类有误时点「提为交付物」人工覆盖。
              </div>
            </div>
          ) : null}

          {step === 2 ? (
            <div className="grid gap-3 p-4 xl:grid-cols-[minmax(0,1.35fr)_minmax(240px,0.65fr)]">
              <section className="rounded-[12px] border border-[#bed8ca] bg-paper-raised p-4">
                <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
                  <h4 className="text-sm font-semibold">平台 / 人工核验</h4>
                  <span className="text-[12px] text-ink-muted">
                    {machineChecks.length > 0
                      ? `${machinePassCount} / ${machineChecks.length} 通过`
                      : "暂无记录"}
                  </span>
                </div>
                {machineChecks.length > 0 ? (
                  <div className="space-y-2">
                    {machineChecks.map((check) => (
                      <CheckRow key={check.name} check={check} />
                    ))}
                  </div>
                ) : (
                  <p className="rounded-[10px] bg-paper-deep px-3.5 py-4 text-[13px] leading-relaxed text-ink-muted">
                    这一棒还没有平台机检或人工复核记录。请查看运行日志、Diff
                    和实际产物，不要把模型自检当作平台结论。
                  </p>
                )}
              </section>
              <section className="rounded-[12px] border border-line bg-[#f4f6f7] p-4">
                <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
                  <h4 className="text-sm font-semibold">模型自检</h4>
                  <span className="text-[12px] text-ink-muted">
                    仅供参考 · 无决策权
                  </span>
                </div>
                {selfChecks.length > 0 ? (
                  <div className="space-y-2">
                    {selfChecks.map((check) => (
                      <CheckRow key={check.name} check={check} />
                    ))}
                  </div>
                ) : (
                  <p className="text-[13px] leading-relaxed text-ink-muted">
                    模型没有提交自检记录。
                  </p>
                )}
                <p className="mt-3 text-[12px] leading-[1.65] text-ink-muted">
                  模型自检不会覆盖 daemon 的退出码，也不会替你按下“接受”。
                </p>
              </section>
            </div>
          ) : null}

          {step === 3 ? (
            <div className="p-4">
              <div
                className={`grid gap-3 ${hasRepository ? "md:grid-cols-2" : ""}`}
              >
                <article
                  className={`flex min-w-0 flex-col rounded-[13px] border border-line border-t-[3px] border-t-ember bg-paper-raised p-4 ${
                    handoffAccepted ? "bg-success-soft" : ""
                  }`}
                >
                  <div className="flex items-center justify-between gap-3">
                    <h4 className="text-base font-semibold">1 · 接受交接</h4>
                    <DecisionBadge accepted={handoffAccepted} />
                  </div>
                  <p className="mt-2 text-[13px] leading-[1.7] text-ink-muted">
                    确认这一棒的交付物、证据和下一棒说明足够继续使用。
                  </p>
                  <p className="mt-2 text-[13px] leading-[1.7] text-ink">
                    {isLastTurn
                      ? "批准后：当前棒与整条路线完成。"
                      : `批准后：当前棒完成，第 ${position + 1} 棒立即激活。`}
                  </p>
                  <p className="mt-1 text-[12px] leading-[1.7] text-ink-muted">
                    不合并代码、不创建 PR，也不要求你先接受代码。
                  </p>
                  <div className="mt-auto flex flex-wrap gap-2 pt-4">
                    {canApprove ? (
                      confirming ? (
                        <>
                          <button
                            type="button"
                            className={buttonPrimaryClass}
                            onClick={onApprove}
                            disabled={approving}
                          >
                            {approving ? "正在批准…" : "确认批准"}
                          </button>
                          <button
                            type="button"
                            className={buttonSecondaryClass}
                            onClick={onCancelApproval}
                            disabled={approving}
                          >
                            取消
                          </button>
                        </>
                      ) : (
                        <button
                          type="button"
                          className={`${buttonPrimaryClass} min-h-[44px] flex-1`}
                          onClick={onStartApproval}
                          disabled={missingArtifacts > 0 || handoffAccepted}
                          title={
                            missingArtifacts > 0
                              ? "存在缺失交付物，不能批准"
                              : undefined
                          }
                        >
                          {handoffAccepted
                            ? "交接已接受"
                            : missingArtifacts > 0
                              ? `批准交接（${missingArtifacts} 项缺失）`
                              : "批准交接"}
                        </button>
                      )
                    ) : (
                      <p className="text-[12px] leading-relaxed text-ink-muted">
                        工作区管理者或任务创建者可以批准这份交接。
                      </p>
                    )}
                  </div>
                </article>

                {hasRepository ? (
                  <article
                    className={`flex min-w-0 flex-col rounded-[13px] border border-line border-t-[3px] border-t-[#61747b] bg-paper-raised p-4 ${
                      codeAccepted ? "bg-success-soft" : ""
                    }`}
                  >
                    <div className="flex items-center justify-between gap-3">
                      <h4 className="text-base font-semibold">2 · 接受代码</h4>
                      <DecisionBadge accepted={codeAccepted} />
                    </div>
                    <p className="mt-2 text-[13px] leading-[1.7] text-ink-muted">
                      确认当前分支与 Diff 可以进入主分支，关注的是代码本身。
                    </p>
                    <p className="mt-2 text-[13px] leading-[1.7] text-ink">
                      {codeAccepted
                        ? `代码已接受${handoff.code_accepted_at ? ` · ${formatDateTime(handoff.code_accepted_at)}` : ""}；分支仍未合并。`
                        : "接受后：只记录代码验收结论，仍由你创建 PR 或人工合并。"}
                    </p>
                    <p className="mt-1 text-[12px] leading-[1.7] text-ink-muted">
                      不会代替交接验收，也不会单独推进接力路线。
                    </p>
                    <div className="mt-auto flex flex-wrap gap-2 pt-4">
                      <button
                        type="button"
                        className={`${buttonSecondaryClass} min-h-[44px]`}
                        onClick={onViewDiff}
                      >
                        查看 Diff
                      </button>
                      {canApprove ? (
                        <button
                          type="button"
                          className={`${buttonSecondaryClass} min-h-[44px] flex-1`}
                          onClick={onAcceptCode}
                          disabled={codeAccepted || acceptingCode}
                        >
                          {acceptingCode
                            ? "正在接受…"
                            : codeAccepted
                              ? "代码已接受"
                              : "接受代码"}
                        </button>
                      ) : null}
                    </div>
                  </article>
                ) : null}
              </div>
              <p className="mt-3 text-center text-[11px] leading-[1.6] text-ink-muted">
                交付物与检查来自本棒交接；模型不能修改 daemon 的机器核验结果。
              </p>
            </div>
          ) : null}
        </div>

        <div className="flex flex-wrap items-center gap-2 border-t border-[#e4ebec] bg-[#fafcfc] px-4 py-3">
          <button
            type="button"
            className={buttonSecondaryClass}
            onClick={() => setStep((current) => Math.max(1, current - 1))}
            disabled={step === 1}
          >
            上一步
          </button>
          {step < 3 ? (
            <button
              type="button"
              className={buttonPrimaryClass}
              onClick={() => setStep((current) => Math.min(3, current + 1))}
            >
              {step === 1 ? "下一步：检查" : "下一步：验收决定"}
            </button>
          ) : (
            <button
              type="button"
              className={buttonSecondaryClass}
              onClick={() => setStep(1)}
            >
              回到交付物
            </button>
          )}
          <span className="ml-auto text-[12px] text-[#8296a0]">
            {missingArtifacts > 0
              ? "缺失的交付物会阻止批准"
              : `交接 ${handoffAccepted ? "已接受" : "待验收"}${
                  hasRepository
                    ? ` · 代码 ${codeAccepted ? "已接受" : "待验收"} · 主分支不会自动合并`
                    : " · 无代码验收"
                }`}
          </span>
        </div>
      </div>

      <FilePreviewDialog
        slug={slug}
        target={preview}
        onClose={() => setPreview(null)}
      />
    </section>
  );
}
