import type { Turn } from "@/lib/api/types";
import { formatDateTime, holderKindLabel } from "@/lib/issues";
import { HolderAvatar } from "@/components/ui/holder-avatar";
import { TurnStateBadge, waitingLabel } from "@/components/ui/turn-state-badge";

type RouteRailProps = {
  turns: Turn[];
  currentTurnId: string | null | undefined;
};

export function RouteRail({ turns, currentTurnId }: RouteRailProps) {
  return (
    <section aria-label="路线" className="min-w-0">
      <div className="flex items-baseline justify-between">
        <h2 className="font-display text-xl font-semibold">路线</h2>
        <span className="font-mono text-[11px] uppercase tracking-[0.12em] text-ink-muted">
          {turns.length} 棒
        </span>
      </div>

      <ol className="mt-4 space-y-2.5">
        {turns.map((turn) => {
          const isCurrent = turn.id === currentTurnId;
          return (
            <li key={turn.id}>
              <div
                className={
                  isCurrent
                    ? "rounded-lg border-2 border-ember bg-paper-raised p-4"
                    : "rounded-lg border border-line bg-paper-raised p-4"
                }
              >
                <div className="flex items-center justify-between gap-3">
                  <span className="font-mono text-[11px] uppercase tracking-[0.12em] text-ink-muted">
                    第 {turn.position} 棒{isCurrent ? " · 当前" : ""}
                  </span>
                  <TurnStateBadge state={turn.state} />
                </div>

                <p
                  className={`mt-2 ${isCurrent ? "text-base font-semibold" : "font-medium"}`}
                >
                  {turn.title}
                </p>

                <div className="mt-2.5 flex items-center gap-2.5">
                  <HolderAvatar
                    kind={turn.holder_kind}
                    label={turn.holder_label}
                    color={turn.holder_color}
                    size="sm"
                  />
                  <div className="min-w-0">
                    <p className="truncate text-sm leading-tight">
                      {turn.holder_label || "未绑定"}
                    </p>
                    <p className="font-mono text-[10px] uppercase tracking-wider text-ink-muted">
                      {holderKindLabel(turn.holder_kind)}
                    </p>
                  </div>
                </div>

                {turn.state === "waiting" ? (
                  <p className="mt-2.5 text-xs font-medium text-danger">
                    {waitingLabel(turn.waiting_reason)}
                  </p>
                ) : null}

                {turn.state === "done" || turn.state === "skipped" ? (
                  <p className="mt-2 text-[11px] text-ink-muted">
                    完成于 {formatDateTime(turn.completed_at)}
                  </p>
                ) : null}

                {turn.handoff ? (
                  <details className="mt-2.5 border-t border-line pt-2.5">
                    <summary className="cursor-pointer text-xs font-medium text-ink-muted hover:text-ink">
                      来自 {turn.holder_label} 的交接
                    </summary>
                    <div className="mt-2 space-y-2 text-sm leading-relaxed">
                      <p>{turn.handoff.summary}</p>
                      {turn.handoff.next_brief ? (
                        <div>
                          <p className="font-mono text-[10px] uppercase tracking-wider text-ink-muted">
                            下一棒说明
                          </p>
                          <p className="mt-0.5 text-ink-muted">
                            {turn.handoff.next_brief}
                          </p>
                        </div>
                      ) : null}
                      {turn.handoff.open_questions.length > 0 ? (
                        <div>
                          <p className="font-mono text-[10px] uppercase tracking-wider text-ink-muted">
                            未决问题
                          </p>
                          <ul className="mt-0.5 list-disc space-y-1 pl-4 text-ink-muted">
                            {turn.handoff.open_questions.map((question) => (
                              <li key={question}>{question}</li>
                            ))}
                          </ul>
                        </div>
                      ) : null}
                      <p className="font-mono text-[10px] uppercase tracking-wider text-ink-muted">
                        {turn.handoff.accepted_at
                          ? `已接受于 ${formatDateTime(turn.handoff.accepted_at)}`
                          : "等待人工审核"}
                      </p>
                    </div>
                  </details>
                ) : null}
              </div>
            </li>
          );
        })}
      </ol>
    </section>
  );
}
