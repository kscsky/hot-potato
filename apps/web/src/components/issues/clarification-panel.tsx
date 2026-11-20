"use client";

import { useEffect, useMemo, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { ApiError, apiFetch } from "@/lib/api/client";
import {
  type ClarifyAnswer,
  type ClarifyQuestion,
  type ClarifySession,
} from "@/lib/hooks/clarification";
import { useAgent } from "@/lib/hooks/workspace-data";
import { InvocationLogPanel } from "@/components/issues/invocation-log-panel";
import {
  buttonGhostClass,
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
  inputClass,
} from "@/components/ui/form";

type AnswerState = Record<string, { values: string[]; model: boolean }>;

type ClarificationPanelProps = {
  slug: string;
  issueId: string;
  session: ClarifySession;
  onStarted: () => void;
  onRefresh: () => void;
};

const statusLabels: Record<string, string> = {
  checking: "预检中",
  questions: "澄清中",
  confirm: "待确认",
  clear: "无需澄清",
  confirmed: "已确认",
  skipped: "已跳过",
  failed: "预检失败",
};

export function ClarificationPanel({
  slug,
  issueId,
  session,
  onStarted,
  onRefresh,
}: ClarificationPanelProps) {
  const queryClient = useQueryClient();
  const [answers, setAnswers] = useState<AnswerState>({});
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [autoCancelled, setAutoCancelled] = useState(false);
  const [countdown, setCountdown] = useState(8);
  const [recheckOpen, setRecheckOpen] = useState(false);
  const [recheckReasons, setRecheckReasons] = useState<string[]>([]);
  const [recheckText, setRecheckText] = useState("");
  const agent = useAgent(slug, session.agent_id);
  const adapterId = agent.data?.adapter_id ?? "";
  const enforcedReadOnly = adapterId === "claude" || adapterId === "codex";
  const readOnlyNote = adapterId
    ? enforcedReadOnly
      ? "不写仓库、不推进路线；文件工具只读，MCP 按放行清单"
      : "不写仓库、不推进路线；文件工具为提示词约束，MCP 按放行清单"
    : "不写仓库、不推进路线；MCP 按放行清单";

  const base = `/api/workspaces/${encodeURIComponent(slug)}/issues/${encodeURIComponent(issueId)}/clarification`;

  async function invalidate() {
    await queryClient.invalidateQueries({
      queryKey: ["clarification", slug, issueId],
    });
    await queryClient.invalidateQueries({
      queryKey: ["issue", slug, issueId],
    });
    await queryClient.invalidateQueries({ queryKey: ["issues", slug] });
    await queryClient.invalidateQueries({ queryKey: ["runs", slug] });
    onRefresh();
  }

  async function action(
    path: string,
    body?: Record<string, unknown>,
  ): Promise<boolean> {
    setBusy(true);
    setError(null);
    try {
      await apiFetch(path, { method: "POST", body: body ?? {} });
      await invalidate();
      return true;
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "请求失败，请重试。");
      return false;
    } finally {
      setBusy(false);
    }
  }

  const answered = useMemo(() => {
    return session.questions.filter((question) => {
      const answer = answers[question.id];
      return Boolean(answer?.model || answer?.values.length);
    }).length;
  }, [answers, session.questions]);

  async function submitAnswers() {
    const payload: ClarifyAnswer[] = session.questions.map((question) => ({
      question_id: question.id,
      values: answers[question.id]?.values ?? [],
      model_decide: answers[question.id]?.model ?? false,
    }));
    await action(`${base}/answers`, { answers: payload });
  }

  async function confirm() {
    if (await action(`${base}/confirm`)) {
      onStarted();
    }
  }

  async function more() {
    await action(`${base}/more`);
  }

  const RECHECK_REASONS = ["方向不对", "缺少背景", "范围错了", "问题不相关"];

  function toggleRecheckReason(reason: string) {
    setRecheckReasons((current) =>
      current.includes(reason)
        ? current.filter((item) => item !== reason)
        : [...current, reason],
    );
  }

  async function recheck() {
    const parts = [...recheckReasons];
    const text = recheckText.trim();
    if (text) parts.push(text);
    if (parts.length === 0) {
      setError("请补充这次预检偏在哪、希望重点关注什么。");
      return;
    }
    if (await action(`${base}/recheck`, { note: parts.join("；") })) {
      setRecheckOpen(false);
      setRecheckReasons([]);
      setRecheckText("");
    }
  }

  async function cancelPreflight() {
    if (!session.invocation_id) return;
    await action(
      `/api/workspaces/${encodeURIComponent(slug)}/invocations/${encodeURIComponent(session.invocation_id)}/cancel`,
    );
  }

  useEffect(() => {
    if (session.status !== "clear" || autoCancelled) return;
    const interval = window.setInterval(
      () => setCountdown((value) => Math.max(0, value - 1)),
      1000,
    );
    const timer = window.setTimeout(() => {
      void confirm();
    }, 8000);
    return () => {
      window.clearInterval(interval);
      window.clearTimeout(timer);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [session.status, autoCancelled]);

  if (session.status === "confirmed" || session.status === "skipped") {
    return null;
  }

  function choose(question: ClarifyQuestion, option: string, model = false) {
    setAnswers((current) => {
      const existing = current[question.id] ?? { values: [], model: false };
      if (model) {
        return { ...current, [question.id]: { values: [], model: true } };
      }
      if (question.kind === "multi") {
        const values = existing.values.includes(option)
          ? existing.values.filter((value) => value !== option)
          : [...existing.values, option];
        return { ...current, [question.id]: { values, model: false } };
      }
      return { ...current, [question.id]: { values: [option], model: false } };
    });
  }

  function setText(question: ClarifyQuestion, value: string) {
    setAnswers((current) => ({
      ...current,
      [question.id]: { values: value.trim() ? [value] : [], model: false },
    }));
  }

  return (
    <section
      aria-labelledby="clarification-title"
      className="mt-4 overflow-hidden rounded-[18px] bg-paper-raised"
    >
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-line px-5 py-4">
        <div>
          <h2 id="clarification-title" className="text-base font-semibold">
            需求预检
          </h2>
          <p className="mt-0.5 text-[12px] text-ink-muted">
            {session.agent_name} · {session.runtime_name} · {readOnlyNote}
          </p>
        </div>
        <div className="flex items-center gap-2">
          <span className="rounded-full bg-butter/20 px-2.5 py-1 text-[11px] font-medium text-ink">
            {statusLabels[session.status] ?? session.status}
          </span>
          <span className="text-[11px] text-ink-muted">
            第 {session.round} / {session.max_rounds} 轮
          </span>
        </div>
      </div>

      <div className="space-y-4 px-5 py-4">
        {session.status === "checking" ? (
          <div className="flex items-start gap-3 rounded-[12px] bg-paper-deep px-4 py-3">
            <span className="mt-1 h-2 w-2 shrink-0 animate-pulse rounded-full bg-ember" />
            <div className="flex-1">
              <p className="text-[13px] font-medium">
                {session.agent_name}{" "}
                正在读任务说明和团队记忆，判断能否直接开工。
              </p>
              <p className="mt-1 text-[12px] text-ink-muted">
                文件工具只读、不写仓库，通常 30 秒内出结果，超过 3
                分钟会被自动终止。卡住时可以取消后重试。
              </p>
              <div className="mt-2">
                <button
                  type="button"
                  onClick={() => void cancelPreflight()}
                  disabled={busy || !session.invocation_id}
                  className={buttonGhostClass}
                >
                  {busy ? "取消中…" : "取消预检"}
                </button>
              </div>
            </div>
          </div>
        ) : null}

        {session.status === "checking" && session.recheck_note ? (
          <div className="rounded-[12px] bg-paper-deep px-4 py-3 text-[13px] leading-[1.7]">
            <span className="mb-1 block text-[11px] text-ink-muted">
              你补充的信息 · 已注入本次预检（第 {session.round} 轮作废归档，
              不带入本次）
            </span>
            {session.recheck_note}
          </div>
        ) : null}

        {session.status === "checking" && session.invocation_id ? (
          <InvocationLogPanel
            slug={slug}
            invocationId={session.invocation_id}
            active
            emptyText="预检已派发，等待 daemon 认领…"
          />
        ) : null}

        {session.status !== "checking" && session.invocation_id ? (
          <details className="rounded-[12px] border border-line bg-paper px-4 py-3">
            <summary className="cursor-pointer text-[12px] font-medium text-ink-muted">
              查看预检过程
            </summary>
            <div className="mt-3">
              <InvocationLogPanel
                slug={slug}
                invocationId={session.invocation_id}
                active={false}
                emptyText="这一轮预检没有留下日志。"
              />
            </div>
          </details>
        ) : null}

        {session.status === "failed" ? (
          <div className="rounded-[12px] border border-danger/30 bg-danger-soft px-4 py-3 text-[13px] text-danger">
            <div className="flex flex-wrap items-center gap-2">
              {session.failure_class ? (
                <span className="rounded-full border border-danger/40 bg-white/60 px-2.5 py-0.5 text-[11.5px] font-bold">
                  {session.failure_class === "infra"
                    ? "基础设施故障"
                    : session.failure_class === "parse"
                      ? "结果解析失败"
                      : session.failure_class === "timeout"
                        ? "超时"
                        : "进程退出"}
                  {session.failure_subtype
                    ? ` · ${session.failure_subtype}`
                    : ""}
                </span>
              ) : null}
              <span>{session.error || "预检失败。"}</span>
            </div>
            {session.history.length > 0 ? (
              <p className="mt-1 text-[12px]">
                澄清是分轮存档的：已完成的 {session.history.length}{" "}
                轮问答原样保留，只重跑失败的这一轮，不需要从头再答。
              </p>
            ) : null}
            {session.failure_class === "infra" ? (
              <p className="mt-1 text-[12px]">
                这是平台侧故障（网关/网络），不是模型的问题；daemon
                已自动重试过，仍失败才转到这里。
              </p>
            ) : null}
          </div>
        ) : null}

        {session.status === "failed" ? (
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={() =>
                void action(`${base}/start`, {
                  turn_id: session.turn_id,
                  runtime_id: session.runtime_id,
                })
              }
              disabled={busy}
              className={buttonPrimaryClass}
            >
              {busy
                ? "重试中…"
                : session.history.length > 0
                  ? `重跑第 ${session.round} 轮（保留已答）`
                  : "重试这一轮"}
            </button>
            <button
              type="button"
              onClick={() => void action(`${base}/skip`, undefined)}
              disabled={busy}
              className={buttonSecondaryClass}
            >
              不再澄清，直接开始
            </button>
            <span className="text-[12px] text-ink-muted">
              已归档的轮次不会丢失；直接开始则放弃剩余追问。
            </span>
          </div>
        ) : null}

        {session.history.length > 0 && session.status !== "confirm" ? (
          <details className="rounded-[12px] border border-line bg-paper px-4 py-3">
            <summary className="cursor-pointer text-[12px] font-medium text-ink-muted">
              已完成的 {session.history.length} 轮回答
            </summary>
            <div className="mt-3 space-y-2">
              {session.history.map((round) => (
                <div key={round.round} className="text-[12px] text-ink-muted">
                  <span className="mr-2 font-mono">第 {round.round} 轮</span>
                  {round.questions.map((question) => {
                    const answer = round.answers.find(
                      (item) => item.question_id === question.id,
                    );
                    return (
                      <div key={question.id} className="mt-1">
                        {question.text} →{" "}
                        <strong className="text-ink">
                          {answer?.model_decide
                            ? "由智能体决定"
                            : answer?.values.join(" / ") || "未回答"}
                        </strong>
                      </div>
                    );
                  })}
                </div>
              ))}
            </div>
          </details>
        ) : null}

        {session.discarded.length > 0 ? (
          <details className="rounded-[12px] border border-line bg-paper px-4 py-3">
            <summary className="cursor-pointer text-[12px] font-medium text-ink-muted">
              归档 · 已作废的 {session.discarded.length}{" "}
              轮预检（只读保留，不带入后续预检）
            </summary>
            <div className="mt-3 space-y-2">
              {session.discarded.map((round) => (
                <div key={round.round} className="text-[12px] text-ink-muted">
                  <span className="mr-2 font-mono">第 {round.round} 轮</span>
                  {round.questions.length > 0 ? (
                    round.questions.map((question) => (
                      <div key={question.id} className="mt-1">
                        {question.text}
                        <strong className="text-ink"> · 随本轮作废</strong>
                      </div>
                    ))
                  ) : (
                    <div className="mt-1">
                      {round.message || "理解确认单"}
                      <strong className="text-ink"> · 随本轮作废</strong>
                    </div>
                  )}
                </div>
              ))}
            </div>
          </details>
        ) : null}

        {recheckOpen &&
        (session.status === "questions" || session.status === "confirm") ? (
          <div className="rounded-[12px] border border-line bg-paper px-4 py-3">
            <p className="text-[13px] font-medium">
              重新预检
              <span className="ml-2 text-[11px] font-normal text-ink-muted">
                第 {session.round} 轮将作废归档 · 补充信息后 {session.agent_name}{" "}
                重新预检
              </span>
            </p>
            <p className="mt-1 text-[12px] text-ink-muted">
              <strong>为什么有效：</strong>
              重新预检只看任务说明 + 你的补充，不会被这一轮跑偏的问题带偏。
            </p>
            <div className="mt-2 flex flex-wrap gap-1.5">
              {RECHECK_REASONS.map((reason) => {
                const on = recheckReasons.includes(reason);
                return (
                  <button
                    key={reason}
                    type="button"
                    onClick={() => toggleRecheckReason(reason)}
                    className={`rounded-[7px] border px-2.5 py-1 text-[12px] ${
                      on
                        ? "border-ink bg-ink text-paper"
                        : "border-line bg-paper-raised hover:border-ink"
                    }`}
                  >
                    {reason}
                  </button>
                );
              })}
            </div>
            <textarea
              className={`${inputClass} mt-2`}
              rows={3}
              value={recheckText}
              onChange={(event) => setRecheckText(event.target.value)}
              placeholder="例如：这篇文章是给考虑转型独立开发的人看的，预检偏到了职业规划。重点是技能半衰期和收入结构…"
              aria-label="补充信息"
            />
            <div className="mt-3 flex flex-wrap items-center gap-2">
              <button
                type="button"
                onClick={() => void recheck()}
                disabled={busy}
                className={buttonPrimaryClass}
              >
                {busy ? "提交中…" : "提交并重新预检"}
              </button>
              <button
                type="button"
                onClick={() => setRecheckOpen(false)}
                disabled={busy}
                className={buttonGhostClass}
              >
                取消，回到当前轮
              </button>
            </div>
          </div>
        ) : null}

        {session.status === "questions" ? (
          <>
            {session.message ? (
              <div className="rounded-[12px] bg-paper-deep px-4 py-3 text-[13px]">
                <strong>{session.agent_name}：</strong>
                {session.message}
              </div>
            ) : null}
            <div className="space-y-4">
              {session.questions.map((question, index) => {
                const selected = answers[question.id];
                return (
                  <div
                    key={question.id}
                    className="rounded-[12px] border border-line bg-paper px-4 py-3"
                  >
                    <p className="text-[13px] font-medium">
                      <span className="mr-2 font-mono text-ink-muted">
                        Q{index + 1}
                      </span>
                      {question.text}
                      {question.kind === "multi" ? (
                        <span className="ml-2 text-[11px] text-ink-muted">
                          可多选
                        </span>
                      ) : null}
                    </p>
                    {question.why ? (
                      <p className="mt-1 text-[12px] text-ink-muted">
                        <strong>为什么问：</strong>
                        {question.why}
                      </p>
                    ) : null}
                    <div className="mt-2 flex flex-wrap gap-1.5">
                      {question.options.map((option) => {
                        const on =
                          !selected?.model &&
                          Boolean(selected?.values.includes(option));
                        return (
                          <button
                            key={option}
                            type="button"
                            onClick={() => choose(question, option)}
                            className={`rounded-[7px] border px-2.5 py-1 text-[12px] ${
                              on
                                ? "border-ink bg-ink text-paper"
                                : "border-line bg-paper-raised hover:border-ink"
                            }`}
                          >
                            {option}
                          </button>
                        );
                      })}
                      {question.allow_model_decide ? (
                        <button
                          type="button"
                          onClick={() => choose(question, "", true)}
                          className={`rounded-[7px] border px-2.5 py-1 text-[12px] ${
                            selected?.model
                              ? "border-ember bg-paper-deep text-ink"
                              : "border-line bg-paper-raised text-ink-muted hover:border-ember"
                          }`}
                        >
                          由你决定
                        </button>
                      ) : null}
                    </div>
                    {question.kind === "text" ? (
                      <input
                        className={`${inputClass} mt-2`}
                        type="text"
                        value={selected?.values[0] ?? ""}
                        onChange={(event) =>
                          setText(question, event.target.value)
                        }
                        placeholder="输入你的回答"
                        aria-label={question.text}
                      />
                    ) : null}
                  </div>
                );
              })}
            </div>
            <div>
              <div className="flex items-center justify-between text-[12px] text-ink-muted">
                <span>
                  已回答 {answered} / {session.questions.length}
                </span>
                <span>
                  最多 {session.max_rounds} 轮 · {session.agent_name}{" "}
                  可随时给出确认单
                </span>
              </div>
              <div className="mt-1.5 h-1 overflow-hidden rounded-full bg-paper-deep">
                <div
                  className="h-full rounded-full bg-ember transition-all"
                  style={{
                    width: `${session.questions.length === 0 ? 0 : (answered / session.questions.length) * 100}%`,
                  }}
                />
              </div>
            </div>
            {error ? <FormError>{error}</FormError> : null}
            <div className="flex flex-wrap items-center gap-2">
              <button
                type="button"
                onClick={() => void submitAnswers()}
                disabled={busy || answered < session.questions.length}
                className={buttonPrimaryClass}
              >
                {busy ? "提交中…" : "提交回答"}
              </button>
              <button
                type="button"
                onClick={() => setRecheckOpen(true)}
                disabled={busy || session.round >= session.max_rounds}
                className={buttonGhostClass}
              >
                重新预检
              </button>
              <span className="text-[12px] text-ink-muted">
                提交后 {session.agent_name} 会追问或给出理解确认单
              </span>
            </div>
          </>
        ) : null}

        {session.status === "confirm" && session.understanding ? (
          <>
            <div className="rounded-[12px] border border-leaf/30 bg-paper-deep px-4 py-3 text-[13px]">
              <strong>{session.agent_name} 认为需求已经清楚。</strong>
              确认后第 1 棒立即开工；这份确认单和全部问答会注入运行上下文。
            </div>
            <div className="overflow-hidden rounded-[12px] border border-line bg-paper">
              <div className="border-b border-line px-4 py-3">
                <p className="text-[11px] font-medium text-ink-muted">
                  我理解的任务
                </p>
                <p className="mt-1 text-[14px]">
                  {session.understanding.task || session.message}
                </p>
              </div>
              {session.understanding.decisions.length > 0 ? (
                <div className="border-b border-line px-4 py-3">
                  <p className="text-[11px] font-medium text-ink-muted">
                    关键决策（来自你的回答）
                  </p>
                  <div className="mt-1.5 space-y-1.5">
                    {session.understanding.decisions.map((decision, index) => (
                      <p
                        key={`${decision.from}-${index}`}
                        className="text-[13px]"
                      >
                        <span className="mr-2 rounded bg-paper-deep px-1.5 py-0.5 font-mono text-[11px] text-ink-muted">
                          {decision.from}
                        </span>
                        {decision.text}
                      </p>
                    ))}
                  </div>
                </div>
              ) : null}
              {session.understanding.plan.length > 0 ? (
                <div className="border-b border-line px-4 py-3">
                  <p className="text-[11px] font-medium text-ink-muted">
                    计划交付
                  </p>
                  <ul className="mt-1 list-disc space-y-1 pl-4 text-[13px]">
                    {session.understanding.plan.map((item, index) => (
                      <li key={index}>{item}</li>
                    ))}
                  </ul>
                </div>
              ) : null}
              {session.understanding.risks.length > 0 ? (
                <div className="px-4 py-3">
                  <p className="text-[11px] font-medium text-ink-muted">
                    仍需你接受的风险
                  </p>
                  <ul className="mt-1 list-disc space-y-1 pl-4 text-[13px]">
                    {session.understanding.risks.map((item, index) => (
                      <li key={index}>{item}</li>
                    ))}
                  </ul>
                </div>
              ) : null}
            </div>
            {error ? <FormError>{error}</FormError> : null}
            <div className="flex flex-wrap items-center gap-2">
              <button
                type="button"
                onClick={() => void confirm()}
                disabled={busy}
                className={buttonPrimaryClass}
              >
                {busy ? "启动中…" : "确认理解无误，开始执行"}
              </button>
              <button
                type="button"
                onClick={() => void more()}
                disabled={busy || session.round >= session.max_rounds}
                className={buttonSecondaryClass}
              >
                继续澄清
              </button>
              <button
                type="button"
                onClick={() => setRecheckOpen(true)}
                disabled={busy || session.round >= session.max_rounds}
                className={buttonGhostClass}
              >
                重新预检
              </button>
            </div>
          </>
        ) : null}

        {session.status === "clear" ? (
          <>
            <div className="rounded-[12px] border border-leaf/30 bg-paper-deep px-4 py-3 text-[13px]">
              <strong>
                {session.agent_name} 预检完成：任务边界清晰，可以直接开工。
              </strong>
              <p className="mt-1 text-[12px] text-ink-muted">
                未改动仓库文件；MCP 调用按你的放行清单执行。
              </p>
            </div>
            <div className="rounded-[12px] border border-line bg-paper px-4 py-3">
              <p className="text-[11px] font-medium text-ink-muted">
                我对任务的理解
              </p>
              <p className="mt-1 text-[13px]">
                {session.understanding?.task || session.message}
              </p>
              {session.assumptions.length > 0 ? (
                <>
                  <p className="mt-3 text-[11px] font-medium text-ink-muted">
                    将带着这些假设开工
                  </p>
                  <ul className="mt-1 list-disc space-y-1 pl-4 text-[13px]">
                    {session.assumptions.map((item, index) => (
                      <li key={index}>{item}</li>
                    ))}
                  </ul>
                </>
              ) : null}
            </div>
            {error ? <FormError>{error}</FormError> : null}
            <div className="flex flex-wrap items-center gap-2">
              <button
                type="button"
                onClick={() => {
                  setAutoCancelled(true);
                  void confirm();
                }}
                disabled={busy}
                className={buttonPrimaryClass}
              >
                {busy ? "启动中…" : "开始执行"}
              </button>
              <button
                type="button"
                onClick={() => setAutoCancelled(true)}
                disabled={busy || autoCancelled}
                className={buttonGhostClass}
              >
                {autoCancelled
                  ? "已取消自动开始"
                  : `取消自动开始（${countdown}s）`}
              </button>
            </div>
          </>
        ) : null}

        {session.status === "checking" ? (
          <p className="text-[12px] text-ink-muted">
            文件工具只读不写仓库 ·
            开始方式在创建任务时选定，预检结束后自动进入确认或下一轮提问。
          </p>
        ) : null}
      </div>
    </section>
  );
}
