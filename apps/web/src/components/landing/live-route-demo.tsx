"use client";

import { useState } from "react";
import type { TurnState } from "@/lib/api/types";
import { TurnStateBadge } from "@/components/ui/turn-state-badge";
import { buttonPrimaryClass, buttonSecondaryClass } from "@/components/ui/form";

const turns = [
  {
    title: "整理方案",
    holder: "小序",
    kind: "agent" as const,
    note: "盘点迁移风险，给出执行顺序。",
  },
  {
    title: "审核与定向",
    holder: "你",
    kind: "member" as const,
    note: "检查关键假设，为最后一棒留下说明。",
  },
  {
    title: "交付报告",
    holder: "阿渡",
    kind: "agent" as const,
    note: "带着确认过的上下文发布最终稿。",
  },
];

const phaseStates: Record<number, TurnState[]> = {
  0: ["review", "pending", "pending"],
  1: ["done", "ready", "pending"],
  2: ["done", "done", "running"],
  3: ["done", "done", "review"],
  4: ["done", "done", "done"],
};

const phaseActions: Record<number, string> = {
  0: "审核小序的交接",
  1: "交棒",
  2: "看阿渡收尾",
  3: "审核并完成",
  4: "重新演示",
};

const phaseLabels = [
  "第 1 棒待审核",
  "第 2 棒待处理",
  "第 3 棒执行中",
  "第 3 棒待审核",
  "已完成",
];

const phaseCurrent: Record<number, number | null> = {
  0: 0,
  1: 1,
  2: 2,
  3: 2,
  4: null,
};

const announcements: Record<number, string> = {
  0: "小序交来一份交接，正在等你的审核。",
  1: "已批准。第二棒现在轮到你了。",
  2: "你已经交棒，阿渡正在跑最后一棒。",
  3: "阿渡交来了最终交接，审核后即可完成。",
  4: "这条路线已经完成。",
};

function dotClass(state: TurnState) {
  if (state === "done") return "bg-[#55ad88]";
  if (state === "review") return "bg-butter";
  if (state === "ready") return "bg-ember";
  if (state === "running") return "bg-butter hp-pulse";
  if (state === "waiting") return "bg-[#e47a71]";
  return "bg-slate-muted/40";
}

export function LiveRouteDemo() {
  const [phase, setPhase] = useState(0);
  const [stopped, setStopped] = useState(false);

  const states: TurnState[] = stopped
    ? ["done", "waiting", "pending"]
    : phaseStates[phase];
  const currentIndex = stopped ? 1 : phaseCurrent[phase];
  const actionLabel = stopped ? "回到推进中的路线" : phaseActions[phase];

  function advance() {
    if (stopped) {
      setStopped(false);
      setPhase(1);
      return;
    }
    setPhase((current) => (current === 4 ? 0 : current + 1));
  }

  return (
    <div id="live-demo" className="rounded-[24px] bg-paper-raised p-[22px]">
      <div className="flex items-center justify-between gap-3">
        <strong className="text-[15px] font-semibold">发布接力 · HP-142</strong>
        <span className="text-[13px] text-ink-muted">
          {stopped ? "已停住" : phaseLabels[phase]}
        </span>
      </div>

      <p className="sr-only" aria-live="polite">
        {stopped
          ? "这个回合停住了：没有绑定智能体，路线留在原地。"
          : announcements[phase]}
      </p>

      <ol className="mt-2 divide-y divide-line/70">
        {turns.map((turn, index) => {
          const state = states[index];
          const isCurrent = currentIndex === index;
          return (
            <li
              key={turn.title}
              className={
                isCurrent
                  ? "flex items-start gap-3 rounded-[10px] bg-teal-soft px-3 py-3"
                  : "flex items-start gap-3 px-1.5 py-3"
              }
            >
              <span
                aria-hidden="true"
                className={`mt-1.5 h-[7px] w-[7px] shrink-0 rounded-full ${dotClass(state)}`}
              />
              <div className="min-w-0 flex-1">
                <p className="truncate text-sm font-semibold">{turn.title}</p>
                <p className="text-[13px] text-ink-muted">
                  {turn.holder} · {turn.kind === "agent" ? "智能体" : "成员"}
                </p>
                {state === "waiting" ? (
                  <p className="mt-1.5 text-[13px] leading-relaxed text-danger">
                    没有绑定智能体。这个回合会停在这里，直到有人指派新的承接人。
                  </p>
                ) : isCurrent ? (
                  <p className="mt-1.5 text-[13px] leading-relaxed text-ink-muted">
                    {turn.note}
                  </p>
                ) : null}
              </div>
              <TurnStateBadge state={state} isCurrentHolder />
            </li>
          );
        })}
      </ol>

      <div className="flex flex-wrap items-center justify-between gap-3 border-t border-line pt-3.5">
        <p className="max-w-[240px] text-[13px] leading-relaxed text-ink-muted">
          交棒必须带摘要、下一棒说明和未决问题。
        </p>
        <button type="button" className={buttonPrimaryClass} onClick={advance}>
          {actionLabel}
        </button>
      </div>

      <div className="mt-2.5 flex justify-end">
        <button
          type="button"
          className={`${buttonSecondaryClass} min-h-8 px-3 py-1 text-[12px]`}
          onClick={() => {
            if (stopped) {
              setStopped(false);
              setPhase(1);
            } else {
              setStopped(true);
            }
          }}
        >
          {stopped ? "收起停住的回合" : "看一个停住的回合"}
        </button>
      </div>
    </div>
  );
}
