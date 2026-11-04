import type { TurnState } from "@/lib/api/types";

const styles: Record<TurnState, { label: string; className: string }> = {
  pending: {
    label: "排队中",
    className: "border border-line bg-paper text-ink-muted",
  },
  ready: {
    label: "待处理",
    className: "bg-ember text-paper-raised",
  },
  running: {
    label: "执行中",
    className: "bg-butter text-ink",
  },
  review: {
    label: "待审核",
    className: "bg-leaf text-paper-raised",
  },
  waiting: {
    label: "等待中",
    className: "border border-danger bg-paper text-danger",
  },
  done: {
    label: "已完成",
    className: "border border-leaf/50 bg-leaf/10 text-leaf",
  },
  skipped: {
    label: "已跳过",
    className: "border border-line bg-paper text-ink-muted",
  },
};

export function TurnStateBadge({ state }: { state: TurnState }) {
  const style = styles[state] ?? styles.pending;
  return (
    <span
      className={`inline-flex items-center rounded-full px-2.5 py-1 font-mono text-[10px] uppercase tracking-[0.12em] ${style.className}`}
    >
      {style.label}
    </span>
  );
}

const waitingLabels: Record<string, string> = {
  no_agent: "未绑定智能体",
  agent_disabled: "智能体已停用",
  agent_deleted: "智能体已删除",
  agent_failed: "智能体连续失败",
  no_holder: "承接人已离开",
  runtime_offline: "运行时离线",
  no_runtime: "未绑定运行时",
};

export function waitingLabel(reason: string | null | undefined): string {
  if (!reason) return "等待中";
  return waitingLabels[reason] ?? reason;
}
