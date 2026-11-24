import type { TurnState } from "@/lib/api/types";

const styles: Record<TurnState, { label: string; className: string }> = {
  pending: {
    label: "排队中",
    className: "bg-paper-deep text-ink-muted",
  },
  ready: {
    label: "轮到我",
    className: "bg-teal-soft text-ember-strong",
  },
  running: {
    label: "执行中",
    className: "bg-ember text-white",
  },
  review: {
    label: "待审核",
    className: "bg-warning-soft text-[#865814]",
  },
  waiting: {
    label: "等待中",
    className: "bg-danger-soft text-danger",
  },
  done: {
    label: "已完成",
    className: "bg-success-soft text-leaf",
  },
  skipped: {
    label: "已跳过",
    className: "bg-paper-deep text-ink-muted",
  },
};

export function TurnStateBadge({
  state,
  isCurrentHolder,
}: {
  state: TurnState;
  isCurrentHolder: boolean;
}) {
  const style = styles[state] ?? styles.pending;
  const label =
    state === "ready" && !isCurrentHolder ? "等待承接人" : style.label;
  return (
    <span
      className={`inline-flex items-center rounded-full px-2.5 py-1 text-[13px] font-medium leading-[1.35] ${style.className}`}
    >
      {label}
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
  repository_missing: "仓库未映射",
  repository_busy: "仓库忙",
  repository_unsupported: "能力不足",
  adapter_unavailable: "适配器不可用",
  needs_start: "等待开始",
};

export function waitingLabel(reason: string | null | undefined): string {
  if (!reason) return "等待中";
  return waitingLabels[reason] ?? reason;
}

export function waitingDetail(
  reason: string | null | undefined,
  slug: string,
): { title: string; copy: string; href?: string; linkLabel?: string } {
  switch (reason) {
    case "no_agent":
      return {
        title: "为什么停住：没有可用智能体",
        copy: "这一棒的持有者已不可用，系统不会猜一个执行者。改派给其他成员或智能体后，路线会从这一棒继续。",
      };
    case "agent_disabled":
      return {
        title: "为什么停住：智能体已停用",
        copy: "停用的智能体不能再接新活。启用它，或把这一棒改派给其他人。",
        href: `/w/${slug}/agents`,
        linkLabel: "管理智能体",
      };
    case "agent_deleted":
      return {
        title: "为什么停住：智能体已删除",
        copy: "原承接人已经不存在，历史保留，但这一棒必须改派给新的负责人。",
        href: `/w/${slug}/agents`,
        linkLabel: "管理智能体",
      };
    case "agent_failed":
      return {
        title: "为什么停住：智能体运行失败",
        copy: "连续失败已用尽重试次数。运行日志和产物已保留，可以改派或重新发起这一棒。",
      };
    case "no_holder":
      return {
        title: "为什么停住：承接人已离开",
        copy: "这一棒的成员已经不在工作区。指派新的承接人后可以继续。",
      };
    case "runtime_offline":
      return {
        title: "为什么停住：运行时不在线",
        copy: "智能体绑定的机器暂时没有心跳。确认 daemon 在线后回来指派承接人，也可以改派到其他在线机器。",
        href: `/w/${slug}/runtimes`,
        linkLabel: "去处理运行时",
      };
    case "no_runtime":
      return {
        title: "为什么停住：工作区还没有运行时",
        copy: "智能体要跑在一台 daemon 在线的机器上。先创建运行时并复制一次性 token，在本机启动 daemon，再创建智能体绑定它。",
        href: `/w/${slug}/runtimes`,
        linkLabel: "去绑定运行时",
      };
    case "repository_missing":
      return {
        title: "为什么停住：daemon 没有仓库路径",
        copy: "服务端只保存逻辑仓库，本地路径必须由 daemon 的 --repo-map 显式提供。补齐映射后重试这一棒。",
        href: `/w/${slug}/repositories`,
        linkLabel: "查看仓库配置",
      };
    case "repository_busy":
      return {
        title: "为什么停住：仓库正在被占用",
        copy: "直接模式使用仓库真实目录，同一仓库只能串行执行。占用运行结束后这一棒会自动继续。",
        href: `/w/${slug}/issues`,
        linkLabel: "查看占用运行",
      };
    case "repository_unsupported":
      return {
        title: "为什么停住：worktree 能力不足",
        copy: "仓库要求 worktree 模式，但 daemon 没有声明所需能力。升级 daemon 或改派到支持 worktree 的机器。",
        href: `/w/${slug}/runtimes`,
        linkLabel: "查看运行时",
      };
    case "adapter_unavailable":
      return {
        title: "为什么停住：运行时缺少适配器",
        copy: "这个智能体要求的适配器没有在绑定的运行时上声明。升级或配置 daemon，或改派到声明了该适配器的机器；运行时上线后会自动继续。",
        href: `/w/${slug}/runtimes`,
        linkLabel: "查看运行时",
      };
    default:
      return {
        title: "为什么停住",
        copy: "这一棒在等待负责人。补齐承接人后，路线会从原地继续。",
      };
  }
}
