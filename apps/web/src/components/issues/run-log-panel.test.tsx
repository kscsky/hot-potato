import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { Run, RunEvent } from "@/lib/api/types";
import { RunLogPanel } from "./run-log-panel";

const { useRunEventsMock } = vi.hoisted(() => ({
  useRunEventsMock: vi.fn(),
}));

vi.mock("@/lib/hooks/workspace-data", () => ({
  useRunEvents: useRunEventsMock,
}));

const run: Run = {
  id: "run-1",
  issue_id: "issue-1",
  turn_id: "turn-1",
  agent_id: "agent-1",
  runtime_id: "runtime-1",
  runtime_name: "kscsky",
  status: "running",
  attempt: 1,
  max_attempts: 2,
  sandbox_kind: "none",
  sandbox_ref: "",
  started_at: "2026-11-17T08:56:24Z",
  created_at: "2026-11-17T08:56:23Z",
};

const events: RunEvent[] = [
  {
    id: 1,
    seq: 1,
    kind: "status",
    content: "执行中 · 进程存活",
    payload: {
      type: "heartbeat",
      title: "执行中 · 进程存活",
      detail: "已运行 6m 4s · 本次检查无新变更",
      duration_ms: 364000,
    },
    created_at: "2026-11-17T09:02:28Z",
  },
  {
    id: 2,
    seq: 2,
    kind: "status",
    content: "mcp__jira-stdio__jira_get_issue",
    payload: {
      type: "tool",
      title: "mcp__jira-stdio__jira_get_issue",
      detail: "NEOYW-5262 · 读取当前需求",
      duration_ms: 1400,
    },
    created_at: "2026-11-17T09:02:30Z",
  },
];

function renderPanel() {
  useRunEventsMock.mockReturnValue({
    data: { events, next_after: 2 },
    isPending: false,
    isError: false,
  });
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={client}>
      <RunLogPanel
        slug="spud-lab"
        issueId="issue-1"
        run={run}
        canCancel={false}
      />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  useRunEventsMock.mockReset();
});

describe("RunLogPanel heartbeat", () => {
  it("explains that heartbeat does not indicate file reads", () => {
    renderPanel();

    expect(
      screen.getByText(
        "心跳只说明进程存活，不代表正在读取文件；文件变更仅统计运行启动后的新写入，构建产物目录已忽略",
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByText("已运行 6m 4s · 本次检查无新变更"),
    ).toBeInTheDocument();
    expect(screen.queryByText(/最近写入/)).not.toBeInTheDocument();
  });

  it("keeps mobile metadata on the first row and gives the body full width", () => {
    renderPanel();

    const title = screen.getByText("mcp__jira-stdio__jira_get_issue");
    expect(title.parentElement).toHaveClass(
      "col-span-3",
      "col-start-1",
      "row-start-2",
    );
    expect(screen.getByText("1s")).toHaveClass(
      "col-start-3",
      "row-start-1",
      "text-right",
    );
  });
});
