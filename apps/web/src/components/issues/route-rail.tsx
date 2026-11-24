import type { Turn } from "@/lib/api/types";
import { parseHandoffSummary } from "@/lib/handoff";
import { formatDateTime, holderKindLabel, relativeTime } from "@/lib/issues";
import { HolderAvatar } from "@/components/ui/holder-avatar";
import { TurnStateBadge, waitingLabel } from "@/components/ui/turn-state-badge";

type RouteRailProps = {
  turns: Turn[];
  currentTurnId: string | null | undefined;
  userId: string;
};

export function RouteRail({ turns, currentTurnId, userId }: RouteRailProps) {
  return (
    <section
      aria-label="路线"
      className="min-w-0 overflow-hidden rounded-[18px] bg-paper-raised"
    >
      <div className="flex items-center justify-between gap-3 px-[18px] pb-2.5 pt-[18px]">
        <h2 className="text-base font-semibold">路线</h2>
        <span className="text-[13px] text-ink-muted">{turns.length} 棒</span>
      </div>

      <ol className="px-2.5 pb-3">
        {turns.map((turn) => {
          const isCurrent = turn.id === currentTurnId;
          const failed = turn.waiting_reason === "agent_failed";
          const itemTone = isCurrent
            ? failed
              ? "bg-danger-soft"
              : turn.state === "waiting"
                ? "bg-warning-soft"
                : "bg-teal-soft"
            : "hover:bg-paper-deep";
          return (
            <li key={turn.id}>
              <div
                className={`relative grid grid-cols-[28px_minmax(0,1fr)] gap-2.5 rounded-[10px] px-2.5 py-3 transition-colors ${itemTone}`}
              >
                <div className="relative flex justify-center">
                  <span
                    aria-hidden="true"
                    className={`absolute bottom-[-24px] top-7 w-0.5 ${
                      turn.state === "done" || turn.state === "skipped"
                        ? "bg-[#a8cfc0]"
                        : "bg-[#dbe4e6]"
                    } ${turn === turns[turns.length - 1] ? "hidden" : ""}`}
                  />
                  <span
                    className={`relative z-[1] inline-flex h-[26px] w-[26px] items-center justify-center rounded-full border-2 text-[12px] font-semibold ${
                      isCurrent
                        ? failed
                          ? "border-danger bg-danger-soft text-danger"
                          : "border-ember bg-ember text-white"
                        : turn.state === "done" || turn.state === "skipped"
                          ? "border-[#8fc2ad] bg-success-soft text-leaf"
                          : turn.state === "waiting"
                            ? "border-danger bg-danger-soft text-danger"
                            : "border-[#d4dfe2] bg-paper-raised text-ink-muted"
                    }`}
                  >
                    {turn.position}
                  </span>
                </div>

                <div className="min-w-0">
                  <p className="text-sm font-semibold leading-[1.45] break-words">
                    {turn.title}
                  </p>
                  <div className="mt-1.5 flex items-center gap-1.5 text-[13px] text-ink-muted">
                    <HolderAvatar
                      kind={turn.holder_kind}
                      label={turn.holder_label}
                      color={turn.holder_color}
                      size="sm"
                    />
                    <span className="truncate">
                      {turn.holder_label || "未绑定"}
                    </span>
                    <span className="text-[12px]">
                      {holderKindLabel(turn.holder_kind)}
                    </span>
                  </div>
                  <div className="mt-2 flex flex-wrap items-center gap-1.5 text-[13px] text-ink-muted">
                    <TurnStateBadge
                      state={turn.state}
                      isCurrentHolder={
                        turn.holder_kind === "member" &&
                        turn.holder_id === userId
                      }
                    />
                    <span>
                      {turn.state === "waiting"
                        ? waitingLabel(turn.waiting_reason)
                        : turn.state === "done" || turn.state === "skipped"
                          ? formatDateTime(turn.completed_at)
                          : isCurrent
                            ? "当前"
                            : relativeTime(turn.started_at)}
                    </span>
                  </div>

                  {turn.handoff ? (
                    <details className="mt-2">
                      <summary className="cursor-pointer text-[12px] font-medium text-ink-muted hover:text-ink">
                        来自 {turn.holder_label} 的交接
                      </summary>
                      <div className="mt-2 space-y-2 text-[13px] leading-relaxed text-ink-muted">
                        <p>{parseHandoffSummary(turn.handoff.summary).tldr}</p>
                        {turn.handoff.next_brief ? (
                          <p>
                            <span className="font-medium text-ink">
                              下一棒：
                            </span>
                            {turn.handoff.next_brief}
                          </p>
                        ) : null}
                        {turn.handoff.open_questions.length > 0 ? (
                          <ul className="list-disc space-y-1 pl-4">
                            {turn.handoff.open_questions.map((question) => (
                              <li key={question}>{question}</li>
                            ))}
                          </ul>
                        ) : null}
                        <p className="text-[12px]">
                          {turn.handoff.accepted_at
                            ? `已接受于 ${formatDateTime(turn.handoff.accepted_at)}`
                            : "等待人工审核"}
                        </p>
                      </div>
                    </details>
                  ) : null}
                </div>
              </div>
            </li>
          );
        })}
      </ol>
    </section>
  );
}
