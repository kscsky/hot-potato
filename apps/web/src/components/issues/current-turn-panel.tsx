"use client";

import Link from "next/link";
import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useMemo, useRef, useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { IssueDetail, Turn } from "@/lib/api/types";
import { useAgents, useMembers } from "@/lib/hooks/workspace-data";
import { findCurrentTurn, hasLaterTurn, holderKindLabel } from "@/lib/issues";
import { HolderAvatar } from "@/components/ui/holder-avatar";
import {
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
  inputClass,
} from "@/components/ui/form";
import { TurnStateBadge, waitingLabel } from "@/components/ui/turn-state-badge";
import { PassForm } from "./pass-form";
import { RunLogPanel } from "./run-log-panel";

type CurrentTurnPanelProps = {
  slug: string;
  detail: IssueDetail;
  role: string;
  userId: string;
  onRefresh: () => void;
};

export function CurrentTurnPanel({
  slug,
  detail,
  role,
  userId,
  onRefresh,
}: CurrentTurnPanelProps) {
  const current = findCurrentTurn(detail.turns, detail.current_turn_id);
  const canManage = role === "owner" || role === "admin";
  const isIssueCreator = detail.issue.created_by === userId;
  const canCancel = canManage || isIssueCreator;

  if (!current) {
    if (detail.issue.status === "done") {
      return (
        <section className="rounded-lg border border-leaf/50 bg-paper-raised p-6">
          <p className="font-mono text-[11px] uppercase tracking-[0.16em] text-leaf">
            已完成
          </p>
          <h2 className="mt-2 font-display text-2xl font-semibold">
            这颗土豆落地了。
          </h2>
          <p className="mt-2 leading-relaxed text-ink-muted">
            每一棒都已完成或跳过。路线和交接仍可在下方查看。
          </p>
          <Link
            href={`/w/${slug}/issues`}
            className="mt-5 inline-flex rounded-md border border-line bg-paper px-4 py-2.5 font-medium hover:border-potato"
          >
            返回全部任务
          </Link>
        </section>
      );
    }
    return (
      <section className="rounded-lg border border-line bg-paper-raised p-6">
        <h2 className="font-display text-2xl font-semibold">
          当前没有进行中的回合。
        </h2>
        <p className="mt-2 text-ink-muted">这条路线现在没有需要接手的内容。</p>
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

  return (
    <section
      aria-live="polite"
      className="rounded-lg border border-line bg-paper-raised p-6"
    >
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="font-mono text-[11px] uppercase tracking-[0.16em] text-potato">
          当前回合 · 第 {current.position} / {detail.turns.length} 棒
        </p>
        <TurnStateBadge state={current.state} />
      </div>

      <h2 className="mt-2 font-display text-2xl font-semibold tracking-tight">
        {current.title}
      </h2>

      <div className="mt-3 flex items-center gap-2.5">
        <HolderAvatar
          kind={current.holder_kind}
          label={current.holder_label}
          color={current.holder_color}
        />
        <div>
          <p className="text-sm font-medium">
            {current.holder_label || "未绑定"}
          </p>
          <p className="font-mono text-[10px] uppercase tracking-wider text-ink-muted">
            {holderKindLabel(current.holder_kind)}
            {current.holder_kind === "member" && current.holder_id === userId
              ? " · 你"
              : ""}
          </p>
        </div>
      </div>

      {current.brief ? (
        <div className="mt-4 rounded-md border border-line bg-paper p-3.5">
          <p className="font-mono text-[10px] uppercase tracking-wider text-ink-muted">
            本棒说明
          </p>
          <p className="mt-1 text-sm leading-relaxed">{current.brief}</p>
        </div>
      ) : null}

      {current.state === "ready" ? (
        canPass ? (
          <>
            <p className="mt-5 font-display text-lg font-semibold">
              轮到你了。
            </p>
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
          <p className="mt-5 rounded-md border border-line bg-paper p-3.5 text-sm text-ink-muted">
            等待 {current.holder_label} 接手。
          </p>
        )
      ) : null}

      {current.state === "running" ? (
        <div className="mt-5 rounded-md border border-butter/60 bg-butter/15 p-3.5">
          <p className="font-medium">
            {detail.latest_run?.runtime_name
              ? `由 ${detail.latest_run.runtime_name} 执行中。`
              : "Mock Runner 执行中。"}
          </p>
          <p className="mt-1 text-sm text-ink-muted">
            交接到达时页面会自动更新，不需要刷新。执行输出见下方日志。
          </p>
        </div>
      ) : null}

      {current.state === "review" ? (
        <ReviewSection
          slug={slug}
          detail={detail}
          turn={current}
          canApprove={canApprove}
          canManage={canManage}
          onRefresh={onRefresh}
        />
      ) : null}

      {current.state === "waiting" ? (
        <div className="mt-5">
          <div className="rounded-md border border-danger/50 bg-danger/5 p-3.5">
            <p className="font-medium text-danger">
              {waitingLabel(current.waiting_reason)}
            </p>
            <p className="mt-1 text-sm text-ink-muted">
              停住的回合不会被悄悄跳过。请指派承接人，或填写原因后跳过。
            </p>
            {current.waiting_reason === "runtime_offline" ? (
              <p className="mt-2 text-sm text-ink-muted">
                绑定的机器当前离线。daemon 恢复心跳后，这一棒会自动继续。
                <Link
                  href={`/w/${slug}/runtimes`}
                  className="ml-1 font-medium underline decoration-line underline-offset-4 hover:text-ink"
                >
                  查看运行时
                </Link>
              </p>
            ) : null}
            {current.waiting_reason === "no_runtime" ? (
              <p className="mt-2 text-sm text-ink-muted">
                该智能体还没有绑定运行时，且当前环境没有启用 Mock。
                <Link
                  href={`/w/${slug}/runtimes`}
                  className="ml-1 font-medium underline decoration-line underline-offset-4 hover:text-ink"
                >
                  接入运行时
                </Link>
              </p>
            ) : null}
          </div>
          {canManage ? (
            <WaitingActions
              slug={slug}
              detail={detail}
              turn={current}
              onRefresh={onRefresh}
            />
          ) : (
            <p className="mt-3 text-sm text-ink-muted">
              工作区管理者可以指派承接人或跳过这一棒。
            </p>
          )}
        </div>
      ) : null}

      {canManage && current.state === "ready" ? (
        <ManageActions
          slug={slug}
          detail={detail}
          turn={current}
          onRefresh={onRefresh}
        />
      ) : null}

      {current.state === "review" && canManage ? (
        <ManageActions
          slug={slug}
          detail={detail}
          turn={current}
          onRefresh={onRefresh}
          compact
        />
      ) : null}

      {detail.latest_run && detail.latest_run.turn_id === current.id ? (
        <RunLogPanel
          slug={slug}
          issueId={detail.issue.id}
          run={detail.latest_run}
          canCancel={canCancel}
        />
      ) : null}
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
  onRefresh,
}: {
  slug: string;
  detail: IssueDetail;
  turn: Turn;
  canApprove: boolean;
  canManage: boolean;
  onRefresh: () => void;
}) {
  const commit = useCommit(slug, detail.issue.id);
  const { error, setError, handle } = useCommandError(onRefresh);
  const [confirming, setConfirming] = useState(false);
  const [pending, setPending] = useState(false);
  const [resending, setResending] = useState(false);
  const handoff = turn.handoff;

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

  async function sendBack() {
    setResending(true);
    setError(null);
    try {
      const updated = await apiFetch<IssueDetail>(
        `/api/workspaces/${encodeURIComponent(slug)}/issues/${encodeURIComponent(detail.issue.id)}/turns/${encodeURIComponent(turn.id)}/assign`,
        {
          method: "POST",
          body: { holder_kind: "agent", holder_id: turn.holder_id },
        },
      );
      commit(updated);
    } catch (err) {
      handle(err);
    } finally {
      setResending(false);
    }
  }

  return (
    <div className="mt-5">
      <p className="font-display text-lg font-semibold">
        {turn.holder_label} 完成了这一棒。
      </p>
      {handoff ? (
        <div className="mt-3 space-y-3">
          <div className="rounded-md border border-line bg-paper p-3.5">
            <p className="font-mono text-[10px] uppercase tracking-wider text-ink-muted">
              摘要
            </p>
            <p className="mt-1 text-sm leading-relaxed">{handoff.summary}</p>
          </div>
          {handoff.next_brief ? (
            <div className="rounded-md border border-line bg-paper p-3.5">
              <p className="font-mono text-[10px] uppercase tracking-wider text-ink-muted">
                建议的下一棒说明
              </p>
              <p className="mt-1 text-sm leading-relaxed text-ink-muted">
                {handoff.next_brief}
              </p>
            </div>
          ) : null}
          {handoff.open_questions.length > 0 ? (
            <div className="rounded-md border border-line bg-paper p-3.5">
              <p className="font-mono text-[10px] uppercase tracking-wider text-ink-muted">
                未决问题
              </p>
              <ul className="mt-1 list-disc space-y-1 pl-4 text-sm text-ink-muted">
                {handoff.open_questions.map((question) => (
                  <li key={question}>{question}</li>
                ))}
              </ul>
            </div>
          ) : null}
        </div>
      ) : (
        <p className="mt-2 text-sm text-ink-muted">没有记录到交接内容。</p>
      )}

      {canApprove ? (
        <div className="mt-5 flex flex-wrap items-center gap-2">
          {confirming ? (
            <>
              <p className="w-full text-sm text-ink-muted">
                批准后会接受这份交接，并激活下一棒。
              </p>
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
            <button
              type="button"
              className={buttonPrimaryClass}
              onClick={() => setConfirming(true)}
            >
              批准交接
            </button>
          )}
          {canManage && turn.holder_kind === "agent" ? (
            <button
              type="button"
              className={buttonSecondaryClass}
              onClick={sendBack}
              disabled={resending}
            >
              {resending ? "正在退回…" : `退回给 ${turn.holder_label}`}
            </button>
          ) : null}
        </div>
      ) : (
        <p className="mt-5 text-sm text-ink-muted">
          工作区管理者或任务创建者可以审核这份交接。
        </p>
      )}

      {error ? <FormError>{error}</FormError> : null}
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
  return (
    <AssignAndSkip
      slug={slug}
      detail={detail}
      turn={turn}
      onRefresh={onRefresh}
      defaultOpen
    />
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
          className="inline-flex items-center justify-center rounded-md px-4 py-2.5 font-medium text-danger underline decoration-danger/40 underline-offset-4 hover:bg-danger/5"
          onClick={() => setSkipOpen(!skipOpen)}
          aria-expanded={skipOpen}
        >
          跳过这一棒
        </button>
      </div>

      {assignOpen ? (
        <div className="mt-3 rounded-md border border-line bg-paper p-3.5">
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
        <div className="mt-3 rounded-md border border-danger/40 bg-danger/5 p-3.5">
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
              className="inline-flex items-center justify-center rounded-md bg-danger px-4 py-2.5 font-medium text-paper-raised disabled:opacity-60"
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
