import type { Turn } from "@/lib/api/types";

export const VERB_LABELS: Record<string, string> = {
  "issue.created": "创建了任务",
  "issue.completed": "完成了任务",
  "turn.started": "开始了这一棒",
  "turn.passed": "交棒",
  "turn.approved": "批准了交接",
  "turn.code_approved": "接受了代码",
  "turn.reassigned": "重新指派了这一棒",
  "turn.skipped": "跳过了这一棒",
  "turn.waiting": "停住了这一棒",
  "turn.review_requested": "提交待审核",
  "turn.retry_scheduled": "安排了重试",
};

export function verbLabel(verb: string): string {
  return VERB_LABELS[verb] ?? verb.replaceAll(".", " ");
}

export function formatDateTime(value: string | null | undefined): string {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "—";
  return new Intl.DateTimeFormat("zh-CN", {
    month: "numeric",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  }).format(date);
}

export function relativeTime(value: string | null | undefined): string {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "—";
  const diff = Date.now() - date.getTime();
  if (diff < 60_000) return "刚刚";
  if (diff < 3_600_000) return `${Math.floor(diff / 60_000)} 分钟前`;
  if (diff < 86_400_000) return `${Math.floor(diff / 3_600_000)} 小时前`;
  return `${Math.floor(diff / 86_400_000)} 天前`;
}

export function waitedFor(value: string | null | undefined): string {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "—";
  const diff = Date.now() - date.getTime();
  if (diff < 60_000) return "刚刚";
  if (diff < 3_600_000) return `已等 ${Math.floor(diff / 60_000)} 分钟`;
  if (diff < 86_400_000) return `已等 ${Math.floor(diff / 3_600_000)} 小时`;
  return `已等 ${Math.floor(diff / 86_400_000)} 天`;
}

export function roleLabel(role: string | null | undefined): string {
  if (role === "owner") return "所有者";
  if (role === "admin") return "管理员";
  if (role === "member") return "成员";
  if (role === "viewer") return "观察者";
  return role ?? "成员";
}

export function issueStatusLabel(status: string | null | undefined): string {
  if (status === "draft") return "草稿";
  if (status === "active") return "进行中";
  if (status === "done") return "已完成";
  if (status === "cancelled") return "已取消";
  return status ?? "—";
}

export function holderKindLabel(kind: "member" | "agent"): string {
  return kind === "agent" ? "智能体" : "成员";
}

export function hasLaterTurn(turns: Turn[], position: number): boolean {
  return turns.some((turn) => turn.position > position);
}

export function findCurrentTurn(
  turns: Turn[],
  currentTurnId: string | null | undefined,
): Turn | null {
  if (!currentTurnId) return null;
  return turns.find((turn) => turn.id === currentTurnId) ?? null;
}

export function progressLabel(done: number, total: number): string {
  return `已完成 ${done} / ${total} 棒`;
}

export function shouldShowRuntimeSetupGuide({
  issueStatus,
  interventionActive,
  showRuntimePicker,
  agentWaiting,
  runtimes,
}: {
  issueStatus: string;
  interventionActive: boolean;
  showRuntimePicker: boolean;
  agentWaiting: boolean;
  runtimes: Array<{ online: boolean }>;
}): boolean {
  const hasOnlineRuntime = runtimes.some((runtime) => runtime.online);
  return (
    !interventionActive &&
    issueStatus === "active" &&
    !showRuntimePicker &&
    agentWaiting &&
    !hasOnlineRuntime
  );
}
