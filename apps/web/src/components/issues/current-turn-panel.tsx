"use client";

import Link from "next/link";
import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useMemo, useRef, useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { IssueDetail, Turn } from "@/lib/api/types";
import { useAgents, useMembers } from "@/lib/hooks/workspace-data";
import {
  findCurrentTurn,
  formatDateTime,
  hasLaterTurn,
  holderKindLabel,
  waitedFor,
} from "@/lib/issues";
import { HolderAvatar } from "@/components/ui/holder-avatar";
import {
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
  inputClass,
} from "@/components/ui/form";
import {
  TurnStateBadge,
  waitingDetail,
  waitingLabel,
} from "@/components/ui/turn-state-badge";
import { PassForm } from "./pass-form";
import { HandoffSummary } from "./handoff-summary";
import { HandoffContractPanel } from "./handoff-contract";

type CurrentTurnPanelProps = {
  slug: string;
  detail: IssueDetail;
  role: string;
  userId: string;
  onRefresh: () => void;
  runtimePickAvailable?: boolean;
};

const runStatusLabels: Record<string, string> = {
  queued: "正在启动",
  running: "运行中",
  succeeded: "运行成功",
  failed: "运行失败",
  cancelled: "已取消",
};

export function CurrentTurnPanel({
  slug,
  detail,
  role,
  userId,
  onRefresh,
  runtimePickAvailable = false,
}: CurrentTurnPanelProps) {
  const current = findCurrentTurn(detail.turns, detail.current_turn_id);
  const canManage = role === "owner" || role === "admin";
  const isIssueCreator = detail.issue.created_by === userId;
  const completed = detail.issue.status === "done";

  if (!current || (completed && current.state === "done")) {
    if (completed) {
      return <CompletedTurn detail={detail} slug={slug} />;
    }
    return (
      <section className="overflow-hidden rounded-[18px] bg-paper-raised p-6">
        <h2 className="font-display text-2xl font-medium tracking-[-0.03em]">
          当前没有进行中的回合。
        </h2>
        <p className="mt-2 text-sm text-ink-muted">
          这条路线现在没有需要接手的内容。
        </p>
      </section>
    );
  }

  const canPass =
    current.state === "ready" &&
    (canManage ||
      (current.holder_kind === "member" && current.holder_id === userId));
  const canApprove =
    current.state === "review" && (canManage || isIssueCreator);
  const hasNext = hasLaterTurn(detail.turns, current.position);
  const isLastTurn = !hasNext;
  const handoff = current.handoff;
  const latestRun =
    detail.latest_run && detail.latest_run.turn_id === current.id
      ? detail.latest_run
      : null;
  const runtimeWaiting =
    current.waiting_reason === "no_runtime" ||
    current.waiting_reason === "runtime_offline" ||
    current.waiting_reason === "needs_start";
  const stop =
    current.state === "waiting" && !(runtimeWaiting && runtimePickAvailable)
      ? waitingDetail(current.waiting_reason, slug)
      : null;
  const failed = current.waiting_reason === "agent_failed";

  const chips: { label: string }[] = [];
  if (handoff) {
    chips.push({
      label: handoff.accepted_at ? "交接已接受" : "交接待审核",
    });
  }
  if (latestRun) {
    chips.push({
      label: runStatusLabels[latestRun.status] ?? latestRun.status,
    });
  }
  if (current.state === "waiting") {
    chips.push({ label: waitingLabel(current.waiting_reason) });
  }
  if (current.state === "running") {
    chips.push({ label: "实时日志" });
  }

  const waitedLabel =
    current.state === "review"
      ? `交接于 ${formatDateTime(current.completed_at)}`
      : current.state === "running"
        ? `开始于 ${formatDateTime(current.started_at)}`
        : current.state === "waiting"
          ? waitedFor(current.started_at)
          : current.state === "done"
            ? `完成于 ${formatDateTime(current.completed_at)}`
            : "轮到你接手";

  return (
    <section
      aria-live="polite"
      className="overflow-hidden rounded-[18px] bg-paper-raised"
    >
      <div className="flex min-h-[190px] flex-wrap items-start justify-between gap-4 bg-slate px-[26px] py-[26px] text-[#f3f8f8]">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2.5 text-[13px] text-[#a9bdc2]">
            <span>
              第 {current.position} 棒 / 共 {detail.turns.length} 棒
            </span>
            <TurnStateBadge state={current.state} />
          </div>
          <h2 className="mt-3.5 max-w-[580px] font-display text-[28px] font-medium leading-[1.2] tracking-[-0.035em] break-words">
            {current.title}
          </h2>
          <div className="mt-5 flex flex-wrap items-center gap-x-[18px] gap-y-2.5 text-[13px] text-[#a9bdc2]">
            <span className="inline-flex items-center gap-1.5 font-semibold text-[#eff6f6]">
              <HolderAvatar
                kind={current.holder_kind}
                label={current.holder_label}
                color={current.holder_color}
                size="sm"
              />
              {current.holder_label || "未绑定"}
              <small className="text-[13px] font-normal text-[#a9bdc2]">
                {holderKindLabel(current.holder_kind)}
                {current.holder_kind === "member" &&
                current.holder_id === userId
                  ? " · 你"
                  : ""}
              </small>
            </span>
            <span>{waitedLabel}</span>
          </div>
        </div>
        {chips.length > 0 ? (
          <div className="flex flex-wrap gap-1.5">
            {chips.map((chip) => (
              <span
                key={chip.label}
                className="inline-flex items-center rounded-full bg-[#2a444c] px-2.5 py-1 text-[13px] text-[#d5e4e5]"
              >
                {chip.label}
              </span>
            ))}
          </div>
        ) : null}
      </div>

      {current.brief ? (
        <div className="bg-[#f0f4f5] px-[26px] py-5 text-[15px] leading-[1.7] text-[#485c64]">
          {current.brief}
        </div>
      ) : null}

      {stop ? (
        <div className="px-6 pt-5">
          <div
            className={`rounded-[12px] p-4 ${
              failed
                ? "bg-danger-soft text-[#7f3733]"
                : "bg-warning-soft text-warning-ink"
            }`}
          >
            <div className="flex items-start gap-2.5">
              <span className="mt-0.5 font-semibold" aria-hidden="true">
                !
              </span>
              <div className="flex-1">
                <p className="text-sm font-semibold">{stop.title}</p>
                <p className="mt-1 text-sm leading-relaxed">{stop.copy}</p>
                <div className="mt-2 flex flex-wrap items-center gap-2">
                  <span className="rounded-full bg-paper-raised/60 px-2 py-0.5 text-[12px] font-medium">
                    {waitingLabel(current.waiting_reason)}
                  </span>
                  {stop.href ? (
                    <Link
                      href={stop.href}
                      className="text-[13px] font-medium underline underline-offset-4"
                    >
                      {stop.linkLabel}
                    </Link>
                  ) : null}
                  {runtimeWaiting ? (
                    <a
                      href="#runtime-setup-guide"
                      className="text-[13px] font-medium underline underline-offset-4"
                    >
                      了解运行时
                    </a>
                  ) : null}
                </div>
                {runtimeWaiting ? (
                  <p className="mt-2 text-[13px] leading-relaxed">
                    完成引导后回到这里指派承接人。
                  </p>
                ) : null}
              </div>
            </div>
          </div>
        </div>
      ) : null}

      {current.state === "running" ? (
        <div className="px-6 pt-5">
          <div className="flex flex-wrap items-center gap-2 rounded-[12px] bg-teal-soft px-4 py-3 text-sm text-[#244e53]">
            <span className="h-[7px] w-[7px] rounded-full bg-butter" />
            <span className="flex-1">
              <strong className="font-semibold">
                {latestRun?.runtime_name
                  ? `由 ${latestRun.runtime_name} 执行中。`
                  : "智能体正在执行这一棒。"}
              </strong>{" "}
              交接到达时页面会自动更新，不需要刷新。执行输出见下方日志。
            </span>
          </div>
        </div>
      ) : null}

      {current.state === "ready" ? (
        <div className="px-6 pt-5 pb-6">
          {canPass ? (
            <>
              <p className="font-display text-lg font-semibold">轮到你了。</p>
              <p className="mt-1 text-sm text-ink-muted">
                {isLastTurn
                  ? "这是最后一棒。写清摘要即可完成路线。"
                  : "留下摘要，并写给下一棒承接人的说明。"}
              </p>
              <PassForm
                slug={slug}
                issue={detail}
                turn={current}
                hasNext={hasNext}
              />
            </>
          ) : (
            <p className="rounded-[12px] bg-paper-deep px-4 py-3 text-sm text-ink-muted">
              等待 {current.holder_label} 接手。
            </p>
          )}
          {canManage && current.state === "ready" ? (
            <ManageActions
              slug={slug}
              detail={detail}
              turn={current}
              onRefresh={onRefresh}
            />
          ) : null}
        </div>
      ) : null}

      {current.state === "review" ? (
        <ReviewSection
          slug={slug}
          detail={detail}
          turn={current}
          canApprove={canApprove}
          canManage={canManage}
          isLastTurn={isLastTurn}
          onRefresh={onRefresh}
        />
      ) : null}

      {current.state === "waiting" ? (
        <div className="px-6 pt-4 pb-6">
          {canManage ? (
            <WaitingActions
              slug={slug}
              detail={detail}
              turn={current}
              onRefresh={onRefresh}
            />
          ) : (
            <p className="text-sm text-ink-muted">
              工作区管理者可以指派承接人或跳过这一棒。
            </p>
          )}
        </div>
      ) : null}
    </section>
  );
}

function CompletedTurn({
  detail,
  slug,
}: {
  detail: IssueDetail;
  slug: string;
}) {
  const [copied, setCopied] = useState(false);
  const handoff = detail.latest_handoff;

  async function copyBranch() {
    const branch = detail.issue.repository_branch;
    if (!branch) return;
    try {
      await navigator.clipboard.writeText(
        `git fetch origin && git checkout ${branch}`,
      );
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1800);
    } catch {
      // Clipboard may be unavailable; the branch is visible in the repo card.
    }
  }

  return (
    <section className="overflow-hidden rounded-[18px] bg-paper-raised">
      <div className="bg-slate px-[26px] py-[26px] text-[#f3f8f8]">
        <div className="flex items-center gap-2.5 text-[13px] text-[#a9bdc2]">
          <span>路线完成</span>
          <span className="rounded-full bg-success-soft px-2.5 py-1 text-[13px] font-medium text-leaf">
            已完成
          </span>
        </div>
        <h2 className="mt-3.5 font-display text-[28px] font-medium tracking-[-0.035em]">
          这颗土豆落地了。
        </h2>
        <p className="mt-2 max-w-xl text-sm leading-relaxed text-[#a9bdc2]">
          每一棒都已完成或跳过。交接、产物和分支都保留下来，供你审查或
          cherry-pick。
        </p>
      </div>
      {handoff ? (
        <div className="space-y-3 px-6 py-5 text-sm leading-relaxed">
          <div className="rounded-[12px] bg-[#f1f5f6] p-[18px]">
            <p className="text-[13px] font-semibold text-[#61747b]">最终交付</p>
            <HandoffSummary summary={handoff.summary} />
          </div>
          {handoff.next_brief ? (
            <div>
              <p className="text-[13px] font-semibold text-[#61747b]">
                后续说明
              </p>
              <p className="mt-1 text-ink-muted">{handoff.next_brief}</p>
            </div>
          ) : null}
        </div>
      ) : null}
      <div className="flex flex-wrap items-center gap-2 bg-[#e5efee] px-6 py-4">
        {detail.issue.repository_branch ? (
          <button
            type="button"
            onClick={copyBranch}
            className={buttonPrimaryClass}
          >
            {copied ? "已复制分支命令" : "复制分支命令"}
          </button>
        ) : null}
        <Link href={`/w/${slug}/issues/new`} className={buttonSecondaryClass}>
          新建后续任务
        </Link>
        <span className="ml-auto max-w-[240px] text-right text-[13px] text-[#577077]">
          这条路线已落地，不会自动合并到主分支
        </span>
      </div>
    </section>
  );
}

function useCommit(slug: string, issueId: string) {
  const queryClient = useQueryClient();
  return (detail: IssueDetail) => {
    queryClient.setQueryData(["issue", slug, issueId], detail);
    void queryClient.invalidateQueries({ queryKey: ["issues", slug] });
  };
}

function useCommandError(onRefresh: () => void) {
  const [error, setError] = useState<string | null>(null);
  function handle(err: unknown) {
    if (err instanceof ApiError) {
      if (err.code === "turn_state_changed") {
        setError("有人先处理了这一棒，页面已重新加载最新状态。");
        onRefresh();
      } else {
        setError(err.message);
      }
    } else {
      setError("出了点问题，请重试。");
    }
  }
  return { error, setError, handle };
}

function ReviewSection({
  slug,
  detail,
  turn,
  canApprove,
  canManage,
  isLastTurn,
  onRefresh,
}: {
  slug: string;
  detail: IssueDetail;
  turn: Turn;
  canApprove: boolean;
  canManage: boolean;
  isLastTurn: boolean;
  onRefresh: () => void;
}) {
  const commit = useCommit(slug, detail.issue.id);
  const { error, setError, handle } = useCommandError(onRefresh);
  const [confirming, setConfirming] = useState(false);
  const [pending, setPending] = useState(false);
  const [returnOpen, setReturnOpen] = useState(false);
  const [returnReason, setReturnReason] = useState("");
  const [returnMode, setReturnMode] = useState<"resume" | "fresh">("resume");
  const [returning, setReturning] = useState(false);
  const handoff = turn.handoff;
  const missingArtifacts = (handoff?.contract?.artifacts ?? []).filter(
    (artifact) => !artifact.verified,
  ).length;

  async function approve() {
    setPending(true);
    setError(null);
    try {
      const updated = await apiFetch<IssueDetail>(
        `/api/workspaces/${encodeURIComponent(slug)}/issues/${encodeURIComponent(detail.issue.id)}/turns/${encodeURIComponent(turn.id)}/approve`,
        { method: "POST" },
      );
      commit(updated);
      setConfirming(false);
    } catch (err) {
      handle(err);
    } finally {
      setPending(false);
    }
  }

  async function returnTurn() {
    setReturning(true);
    setError(null);
    try {
      const updated = await apiFetch<IssueDetail>(
        `/api/workspaces/${encodeURIComponent(slug)}/issues/${encodeURIComponent(detail.issue.id)}/turns/${encodeURIComponent(turn.id)}/return`,
        {
          method: "POST",
          body: { reason: returnReason, resume: returnMode === "resume" },
        },
      );
      commit(updated);
      setReturnOpen(false);
      setReturnReason("");
    } catch (err) {
      handle(err);
    } finally {
      setReturning(false);
    }
  }

  return (
    <div>
      <div className="px-6 pt-5">
        <p className="text-base font-semibold">
          {turn.holder_label} 完成了这一棒。
        </p>
        {handoff ? (
          <div className="mt-3 space-y-4">
            <div className="rounded-[12px] bg-[#f1f5f6] p-[18px]">
              <p className="text-[13px] font-semibold text-[#61747b]">
                交付摘要
              </p>
              <HandoffSummary summary={handoff.summary} />
            </div>
            {handoff.contract ? (
              <HandoffContractPanel contract={handoff.contract} />
            ) : null}
            {handoff.next_brief ? (
              <div>
                <p className="text-[13px] font-semibold text-[#61747b]">
                  下一棒说明
                </p>
                <p className="mt-1.5 text-[15px] leading-[1.75] text-ink-muted">
                  {handoff.next_brief}
                </p>
              </div>
            ) : null}
            {handoff.open_questions.length > 0 ? (
              <div>
                <p className="text-[13px] font-semibold text-[#61747b]">
                  未决问题
                </p>
                <ul className="mt-1.5 space-y-2">
                  {handoff.open_questions.map((question, index) => (
                    <li
                      key={question}
                      className="flex gap-2 rounded-[10px] bg-warning-soft px-3.5 py-3 text-sm leading-relaxed"
                    >
                      <span className="shrink-0 text-[12px] font-semibold text-[#865814]">
                        Q{index + 1}
                      </span>
                      <span>{question}</span>
                    </li>
                  ))}
                </ul>
              </div>
            ) : null}
            <p className="text-[12px] text-ink-muted">
              {handoff.accepted_at
                ? `已接受于 ${formatDateTime(handoff.accepted_at)}`
                : "等待人工审核"}
            </p>
            {handoff.returned_at && handoff.returned_reason ? (
              <div className="rounded-[10px] bg-warning-soft px-3.5 py-3 text-sm leading-relaxed">
                <p className="text-[12px] font-semibold text-[#865814]">
                  上次退出于 {formatDateTime(handoff.returned_at)}
                </p>
                <p className="mt-1">{handoff.returned_reason}</p>
              </div>
            ) : null}
          </div>
        ) : (
          <p className="mt-2 text-sm text-ink-muted">没有记录到交接内容。</p>
        )}

        {error ? <FormError>{error}</FormError> : null}

        {returnOpen ? (
          <div className="mt-3 rounded-[12px] bg-paper-deep p-3.5">
            <p className="text-sm font-semibold">
              退回给 {turn.holder_label}，选一种改法
            </p>
            <div role="radiogroup" aria-label="退回方式" className="mt-3 grid gap-2">
              <label
                className={`flex cursor-pointer items-start gap-2.5 rounded-[10px] border-[1.5px] bg-paper px-3.5 py-3 ${
                  returnMode === "resume" ? "border-ink" : "border-line"
                }`}
              >
                <input
                  type="radio"
                  name={`return-mode-${turn.id}`}
                  value="resume"
                  checked={returnMode === "resume"}
                  onChange={() => setReturnMode("resume")}
                  className="mt-0.5"
                />
                <span>
                  <span className="text-[13px] font-semibold">
                    基于本次结果修正{" "}
                    <span className="rounded-full bg-teal-soft px-2 py-0.5 text-[11px] font-semibold text-ember-strong">
                      推荐
                    </span>
                  </span>
                  <span className="mt-1 block text-[12px] leading-relaxed text-ink-muted">
                    保留运行目录和已产出文件，{turn.holder_label}{" "}
                    在你指出的问题上接着改，已有进度不丢。
                  </span>
                </span>
              </label>
              <label
                className={`flex cursor-pointer items-start gap-2.5 rounded-[10px] border-[1.5px] bg-paper px-3.5 py-3 ${
                  returnMode === "fresh" ? "border-ink" : "border-line"
                }`}
              >
                <input
                  type="radio"
                  name={`return-mode-${turn.id}`}
                  value="fresh"
                  checked={returnMode === "fresh"}
                  onChange={() => setReturnMode("fresh")}
                  className="mt-0.5"
                />
                <span>
                  <span className="text-[13px] font-semibold">全部重做</span>
                  <span className="mt-1 block text-[12px] leading-relaxed text-ink-muted">
                    清空运行目录从零开始，方向错了、产出没有保留价值时选这个。
                    <span className="text-danger">本次产出会被丢弃。</span>
                  </span>
                </span>
              </label>
            </div>
            <label
              htmlFor="return-reason"
              className="mt-3.5 block text-sm font-medium"
            >
              哪里不对？（必填，原样带给 {turn.holder_label}）
            </label>
            <textarea
              id="return-reason"
              rows={3}
              value={returnReason}
              onChange={(event) => setReturnReason(event.target.value)}
              className={inputClass}
              placeholder="说清楚哪里不对、要改成什么样；这句话是智能体修正的唯一依据。"
            />
            <p className="mt-1.5 text-[12px] leading-relaxed text-ink-muted">
              {returnMode === "resume"
                ? "保留本次运行目录和产物，这段话会注入重跑的提示词，智能体开工前先看到它。"
                : "运行目录会被清空、本次产出不可恢复；这段话仍会注入重跑的提示词。"}
            </p>
            <div className="mt-3 flex items-center gap-2">
              <button
                type="button"
                className="inline-flex min-h-[42px] items-center justify-center rounded-[10px] bg-danger px-4 py-2.5 text-sm font-semibold text-white disabled:opacity-60"
                onClick={returnTurn}
                disabled={returning || returnReason.trim() === ""}
              >
                {returning
                  ? "正在退回…"
                  : returnMode === "resume"
                    ? "退回并修正这一棒"
                    : "退回并重做这一棒"}
              </button>
              <button
                type="button"
                className={buttonSecondaryClass}
                onClick={() => setReturnOpen(false)}
                disabled={returning}
              >
                取消
              </button>
            </div>
          </div>
        ) : null}

        {canManage ? (
          <ManageActions
            slug={slug}
            detail={detail}
            turn={turn}
            onRefresh={onRefresh}
            compact
          />
        ) : null}
      </div>

      <div className="mt-5 flex flex-wrap items-center gap-2 bg-[#e5efee] px-6 py-4">
        {canApprove ? (
          confirming ? (
            <>
              <button
                type="button"
                className={buttonPrimaryClass}
                onClick={approve}
                disabled={pending}
              >
                {pending ? "正在批准…" : "确认批准"}
              </button>
              <button
                type="button"
                className={buttonSecondaryClass}
                onClick={() => setConfirming(false)}
                disabled={pending}
              >
                取消
              </button>
            </>
          ) : (
            <>
              <button
                type="button"
                className={buttonPrimaryClass}
                onClick={() => setConfirming(true)}
                disabled={missingArtifacts > 0}
                title={missingArtifacts > 0 ? "存在缺失交付物，不能通过" : undefined}
              >
                {missingArtifacts > 0
                  ? `通过（${missingArtifacts} 项交付物缺失）`
                  : "批准交接"}
              </button>
              {missingArtifacts > 0 ? (
                <span className="text-[12px] text-danger">
                  智能体声称交付的文件在运行目录里不存在，建议退回修正。
                </span>
              ) : null}
            </>
          )
        ) : (
          <span className="text-sm text-ink-muted">
            工作区管理者或任务创建者可以审核这份交接。
          </span>
        )}
        {canApprove && canManage && turn.holder_kind === "agent" ? (
          <button
            type="button"
            className={buttonSecondaryClass}
            onClick={() => setReturnOpen(!returnOpen)}
            aria-expanded={returnOpen}
          >
            退回给 {turn.holder_label}
          </button>
        ) : null}
        <span className="ml-auto max-w-[220px] text-right text-[13px] text-[#577077]">
          {isLastTurn
            ? "批准后这条路线会结束并保留分支与产物"
            : "批准后下一棒会立即激活"}
        </span>
      </div>
    </div>
  );
}

function WaitingActions({
  slug,
  detail,
  turn,
  onRefresh,
}: {
  slug: string;
  detail: IssueDetail;
  turn: Turn;
  onRefresh: () => void;
}) {
  const canRetry =
    turn.waiting_reason === "agent_failed" && turn.holder_kind === "agent";
  return (
    <div className="space-y-4">
      {canRetry ? (
        <RetryActions slug={slug} detail={detail} turn={turn} onRefresh={onRefresh} />
      ) : null}
      <AssignAndSkip
        slug={slug}
        detail={detail}
        turn={turn}
        onRefresh={onRefresh}
        defaultOpen
      />
    </div>
  );
}

function RetryActions({
  slug,
  detail,
  turn,
  onRefresh,
}: {
  slug: string;
  detail: IssueDetail;
  turn: Turn;
  onRefresh: () => void;
}) {
  const commit = useCommit(slug, detail.issue.id);
  const { error, setError, handle } = useCommandError(onRefresh);
  const [note, setNote] = useState("");
  const [pending, setPending] = useState<"resume" | "fresh" | null>(null);
  const failedRun =
    detail.latest_run &&
    detail.latest_run.turn_id === turn.id &&
    detail.latest_run.status === "failed"
      ? detail.latest_run
      : null;

  async function retry(resume: boolean) {
    setPending(resume ? "resume" : "fresh");
    setError(null);
    try {
      const updated = await apiFetch<IssueDetail>(
        `/api/workspaces/${encodeURIComponent(slug)}/issues/${encodeURIComponent(detail.issue.id)}/turns/${encodeURIComponent(turn.id)}/retry`,
        { method: "POST", body: { resume, note } },
      );
      commit(updated);
      setNote("");
    } catch (err) {
      handle(err);
    } finally {
      setPending(null);
    }
  }

  return (
    <div className="rounded-[12px] border border-line bg-paper-deep p-4">
      <p className="text-sm font-semibold">重试这一棒</p>
      {failedRun?.error_message ? (
        <p className="mt-1 text-[13px] leading-relaxed text-ink-muted">
          上次失败：{failedRun.error_message}
        </p>
      ) : null}
      <label htmlFor="retry-note" className="mt-3 block text-sm font-medium">
        补充说明（可选，会带给 {turn.holder_label}）
      </label>
      <textarea
        id="retry-note"
        rows={2}
        value={note}
        onChange={(event) => setNote(event.target.value)}
        className={inputClass}
        placeholder="例如：换个思路重试，或忽略上次的临时错误。"
      />
      <div className="mt-3 flex flex-wrap items-center gap-2">
        <button
          type="button"
          className={buttonPrimaryClass}
          onClick={() => retry(true)}
          disabled={pending !== null}
        >
          {pending === "resume" ? "正在续跑…" : "带上下文续跑"}
        </button>
        <button
          type="button"
          className={buttonSecondaryClass}
          onClick={() => retry(false)}
          disabled={pending !== null}
        >
          {pending === "fresh" ? "正在重试…" : "全新重试"}
        </button>
        <span className="text-[12px] text-ink-muted">
          续跑会沿用上次的运行文件与失败原因，让智能体接着修。
        </span>
      </div>
      {error ? <FormError>{error}</FormError> : null}
    </div>
  );
}

function ManageActions({
  slug,
  detail,
  turn,
  onRefresh,
  compact = false,
}: {
  slug: string;
  detail: IssueDetail;
  turn: Turn;
  onRefresh: () => void;
  compact?: boolean;
}) {
  return (
    <div
      className={
        compact
          ? "mt-4 border-t border-line pt-4"
          : "mt-5 border-t border-line pt-5"
      }
    >
      <AssignAndSkip
        slug={slug}
        detail={detail}
        turn={turn}
        onRefresh={onRefresh}
      />
    </div>
  );
}

function AssignAndSkip({
  slug,
  detail,
  turn,
  onRefresh,
  defaultOpen = false,
}: {
  slug: string;
  detail: IssueDetail;
  turn: Turn;
  onRefresh: () => void;
  defaultOpen?: boolean;
}) {
  const commit = useCommit(slug, detail.issue.id);
  const { error, setError, handle } = useCommandError(onRefresh);
  const members = useMembers(slug);
  const agents = useAgents(slug);

  const options = useMemo(() => {
    const personOptions = (members.data?.members ?? []).map((member) => ({
      value: `member:${member.user_id}`,
      label: `${member.display_name} · 成员`,
    }));
    const agentOptions = (agents.data?.agents ?? [])
      .filter((agent) => agent.enabled)
      .map((agent) => ({
        value: `agent:${agent.id}`,
        label: `${agent.name} · 智能体`,
      }));
    return [...personOptions, ...agentOptions];
  }, [members.data, agents.data]);

  const currentValue =
    turn.holder_kind === "member"
      ? `member:${turn.holder_id}`
      : `agent:${turn.holder_id}`;

  const [assignOpen, setAssignOpen] = useState(defaultOpen);
  const [selected, setSelected] = useState("");
  const initialized = useRef(false);
  const [assigning, setAssigning] = useState(false);
  const [skipOpen, setSkipOpen] = useState(false);
  const [skipReason, setSkipReason] = useState("");
  const [skipping, setSkipping] = useState(false);

  useEffect(() => {
    if (initialized.current || options.length === 0) return;
    initialized.current = true;
    setSelected(
      options.some((option) => option.value === currentValue)
        ? currentValue
        : options[0].value,
    );
  }, [options, currentValue]);

  async function assign() {
    if (!selected) return;
    const separator = selected.indexOf(":");
    const kind = selected.slice(0, separator);
    const id = selected.slice(separator + 1);
    setAssigning(true);
    setError(null);
    try {
      const updated = await apiFetch<IssueDetail>(
        `/api/workspaces/${encodeURIComponent(slug)}/issues/${encodeURIComponent(detail.issue.id)}/turns/${encodeURIComponent(turn.id)}/assign`,
        { method: "POST", body: { holder_kind: kind, holder_id: id } },
      );
      commit(updated);
      setAssignOpen(false);
    } catch (err) {
      handle(err);
    } finally {
      setAssigning(false);
    }
  }

  async function skip() {
    setSkipping(true);
    setError(null);
    try {
      const updated = await apiFetch<IssueDetail>(
        `/api/workspaces/${encodeURIComponent(slug)}/issues/${encodeURIComponent(detail.issue.id)}/turns/${encodeURIComponent(turn.id)}/skip`,
        { method: "POST", body: { reason: skipReason } },
      );
      commit(updated);
      setSkipOpen(false);
      setSkipReason("");
    } catch (err) {
      handle(err);
    } finally {
      setSkipping(false);
    }
  }

  return (
    <div>
      <div className="flex flex-wrap items-center gap-2">
        <button
          type="button"
          className={buttonSecondaryClass}
          onClick={() => setAssignOpen(!assignOpen)}
          aria-expanded={assignOpen}
        >
          指派承接人
        </button>
        <button
          type="button"
          className="inline-flex min-h-[42px] items-center justify-center rounded-[10px] px-4 py-2.5 text-sm font-semibold text-danger hover:bg-danger-soft"
          onClick={() => setSkipOpen(!skipOpen)}
          aria-expanded={skipOpen}
        >
          跳过这一棒
        </button>
      </div>

      {assignOpen ? (
        <div className="mt-3 rounded-[12px] bg-paper-deep p-3.5">
          <label htmlFor="assign-holder" className="block text-sm font-medium">
            新的承接人
          </label>
          <select
            id="assign-holder"
            value={selected}
            onChange={(event) => setSelected(event.target.value)}
            className={inputClass}
          >
            {options.map((option) => (
              <option key={option.value} value={option.value}>
                {option.label}
              </option>
            ))}
          </select>
          <div className="mt-3 flex items-center gap-2">
            <button
              type="button"
              className={buttonPrimaryClass}
              onClick={assign}
              disabled={assigning || !selected}
            >
              {assigning ? "正在指派…" : "指派"}
            </button>
            <button
              type="button"
              className={buttonSecondaryClass}
              onClick={() => setAssignOpen(false)}
              disabled={assigning}
            >
              取消
            </button>
          </div>
        </div>
      ) : null}

      {skipOpen ? (
        <div className="mt-3 rounded-[12px] bg-danger-soft p-3.5">
          <label htmlFor="skip-reason" className="block text-sm font-medium">
            为什么要跳过这一棒？
          </label>
          <textarea
            id="skip-reason"
            rows={3}
            value={skipReason}
            onChange={(event) => setSkipReason(event.target.value)}
            className={inputClass}
            placeholder="会保留在审计记录里。"
          />
          <div className="mt-3 flex items-center gap-2">
            <button
              type="button"
              className="inline-flex min-h-[42px] items-center justify-center rounded-[10px] bg-danger px-4 py-2.5 text-sm font-semibold text-white disabled:opacity-60"
              onClick={skip}
              disabled={skipping || skipReason.trim() === ""}
            >
              {skipping ? "正在跳过…" : "跳过这一棒"}
            </button>
            <button
              type="button"
              className={buttonSecondaryClass}
              onClick={() => setSkipOpen(false)}
              disabled={skipping}
            >
              取消
            </button>
          </div>
        </div>
      ) : null}

      {error ? <FormError>{error}</FormError> : null}
    </div>
  );
}
