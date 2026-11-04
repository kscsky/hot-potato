"use client";

import { useState } from "react";
import type { TurnState } from "@/lib/api/types";
import { HolderAvatar } from "@/components/ui/holder-avatar";
import { TurnStateBadge } from "@/components/ui/turn-state-badge";
import { buttonPrimaryClass, buttonSecondaryClass } from "@/components/ui/form";

const turns = [
  {
    title: "整理方案",
    holder: "土豆泥",
    kind: "agent" as const,
    color: "potato",
    note: "盘点迁移风险，给出执行顺序。",
  },
  {
    title: "审核与定向",
    holder: "你",
    kind: "member" as const,
    color: "",
    note: "检查关键假设，为最后一棒留下说明。",
  },
  {
    title: "交付报告",
    holder: "薯条",
    kind: "agent" as const,
    color: "ember",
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
  0: "审核土豆泥的交接",
  1: "交棒",
  2: "看薯条收尾",
  3: "审核并完成",
  4: "重新演示",
};

const phaseCurrent: Record<number, number | null> = {
  0: 0,
  1: 1,
  2: 2,
  3: 2,
  4: null,
};

const announcements: Record<number, string> = {
  0: "土豆泥交来一份交接，正在等你的审核。",
  1: "已批准。第二棒现在轮到你了。",
  2: "你已经交棒，薯条正在跑最后一棒。",
  3: "薯条交来了最终交接，审核后即可完成。",
  4: "这条路线已经完成。",
};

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
    <div
      id="live-demo"
      className="rounded-potato border border-line bg-paper-raised p-5 shadow-[0_18px_40px_-24px_rgba(36,23,15,0.45)] sm:p-6"
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="font-mono text-xs uppercase tracking-[0.16em] text-ink-muted">
          现场接力 · 发布 Q3 报告
        </p>
        <span className="rounded-full border border-line px-2.5 py-1 font-mono text-[10px] uppercase tracking-wider text-ink-muted">
          可交互演示
        </span>
      </div>

      <p className="sr-only" aria-live="polite">
        {stopped
          ? "这个回合停住了：没有绑定智能体，路线留在原地。"
          : announcements[phase]}
      </p>

      <ol className="mt-4 space-y-3">
        {turns.map((turn, index) => {
          const state = states[index];
          const isCurrent = currentIndex === index;
          return (
            <li
              key={turn.title}
              className={
                isCurrent
                  ? "rounded-lg border-2 border-ember bg-paper p-4"
                  : "rounded-lg border border-line bg-paper p-4"
              }
            >
              <div className="flex items-center justify-between gap-3">
                <div className="flex min-w-0 items-center gap-3">
                  <HolderAvatar
                    kind={turn.kind}
                    label={turn.holder}
                    color={turn.color}
                  />
                  <div className="min-w-0">
                    <p className="truncate font-medium leading-tight">
                      {turn.title}
                    </p>
                    <p className="font-mono text-[10px] uppercase tracking-wider text-ink-muted">
                      {turn.holder} ·{" "}
                      {turn.kind === "agent" ? "智能体" : "成员"}
                    </p>
                  </div>
                </div>
                <TurnStateBadge state={state} />
              </div>
              <p className="mt-2.5 text-sm leading-relaxed text-ink-muted">
                {state === "waiting"
                  ? "没有绑定智能体。这个回合会停在这里，直到有人指派新的承接人。"
                  : turn.note}
              </p>
            </li>
          );
        })}
      </ol>

      <div className="mt-4 flex flex-wrap items-center gap-2">
        <button type="button" className={buttonPrimaryClass} onClick={advance}>
          {actionLabel}
        </button>
        <button
          type="button"
          className={buttonSecondaryClass}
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

      <p className="mt-3 font-mono text-[10px] uppercase tracking-wider text-ink-muted">
        同一时刻只有一棒 · 必须交接 · 停住可见
      </p>
    </div>
  );
}
