import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type {
  Artifact,
  IssueDetail,
  Run,
  RunEvent,
  Turn,
} from "@/lib/api/types";
import { InterventionPanel } from "./intervention-panel";

const { apiFetchMock, apiUploadMock, useRunEventsMock, useIssueArtifactsMock } =
  vi.hoisted(() => ({
    apiFetchMock: vi.fn(),
    apiUploadMock: vi.fn(),
    useRunEventsMock: vi.fn(),
    useIssueArtifactsMock: vi.fn(),
  }));

vi.mock("@/lib/api/client", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/api/client")>()),
  apiFetch: apiFetchMock,
  apiUpload: apiUploadMock,
}));
vi.mock("@/lib/hooks/workspace-data", () => ({
  useRunEvents: useRunEventsMock,
}));
vi.mock("@/lib/hooks/platform", () => ({
  useIssueArtifacts: useIssueArtifactsMock,
}));
vi.mock("./current-turn-panel", () => ({ AssignAndSkip: () => null }));

const turn: Turn = {
  id: "turn-1",
  position: 1,
  title: "整理职位正文",
  brief: "保留已经采集的结果。",
  holder_kind: "agent",
  holder_id: "agent-1",
  holder_label: "dhs",
  holder_color: "teal",
  state: "waiting",
  waiting_reason: "agent_failed",
  started_at: "2026-11-18T03:00:00Z",
  completed_at: null,
  handoff: null,
};
const run: Run = {
  id: "run-1",
  issue_id: "issue-1",
  turn_id: turn.id,
  agent_id: "agent-1",
  runtime_id: "runtime-1",
  runtime_name: "本机",
  status: "failed",
  attempt: 1,
  max_attempts: 1,
  error_code: "agent_failed",
  error_message: "job_detail code 38「请登录后使用」；code 35「IP异常」",
  started_at: "2026-11-18T03:00:00Z",
  finished_at: "2026-11-18T03:05:00Z",
  sandbox_kind: "none",
  sandbox_ref: "",
  created_at: "2026-11-18T02:59:59Z",
};
const detail: IssueDetail = {
  issue: {
    id: "issue-1",
    workspace_id: "workspace-1",
    title: "采集职位",
    description: "采集并整理。",
    status: "active",
    created_by: "user-1",
    created_at: "2026-11-18T02:00:00Z",
    updated_at: "2026-11-18T03:05:00Z",
  },
  turns: [turn],
  current_turn_id: turn.id,
  latest_run: run,
  latest_handoff: null,
  activities: [],
};
const artifact: Artifact = {
  id: "artifact-1",
  run_id: run.id,
  issue_id: detail.issue.id,
  kind: "file",
  name: "tools/jobs.csv",
  mime_type: "text/csv",
  size_bytes: 20,
  sha256: "abc",
  external_url: "",
  created_at: "2026-11-18T03:01:00Z",
};
const events: RunEvent[] = [
  {
    id: 1,
    seq: 1,
    kind: "status",
    content: "启动",
    payload: { type: "lifecycle", title: "启动 Agent CLI" },
    created_at: "2026-11-18T03:00:00Z",
  },
  {
    id: 2,
    seq: 2,
    kind: "stdout",
    content: "读取职位",
    payload: {
      type: "tool",
      title: "读取职位详情",
      detail: "code 38 · 请登录后使用",
      duration_ms: 1400,
    },
    created_at: "2026-11-18T03:01:00Z",
  },
];

function Wrapper({ children }: { children: ReactNode }) {
  return (
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      {children}
    </QueryClientProvider>
  );
}

beforeEach(() => {
  apiFetchMock.mockReset();
  apiUploadMock.mockReset();
  useRunEventsMock.mockReturnValue({
    data: { events, next_after: 2 },
    isPending: false,
    isError: false,
  });
  useIssueArtifactsMock.mockReturnValue({
    data: {
      artifacts: [
        artifact,
        { ...artifact, id: "old", run_id: "old-run", name: "old.log" },
      ],
    },
    isPending: false,
  });
});

describe("InterventionPanel", () => {
  it("显示真实错误、当前运行产物与事件，并携带说明断点续跑", async () => {
    apiFetchMock.mockResolvedValue(detail);
    render(
      <Wrapper>
        <InterventionPanel
          slug="spud-lab"
          detail={detail}
          turn={turn}
          run={run}
          canRetry
          onRefresh={vi.fn()}
        />
      </Wrapper>,
    );

    expect(
      screen.getByRole("heading", { name: "登录或访问受限，需要你处理" }),
    ).toBeInTheDocument();
    expect(screen.getByText(/job_detail code 38/)).toBeInTheDocument();
    expect(screen.getByText("tools/jobs.csv")).toBeInTheDocument();
    expect(screen.queryByText("old.log")).not.toBeInTheDocument();
    expect(screen.getByText("读取职位详情")).toBeInTheDocument();
    expect(screen.getByText(/code 38 · 请登录后使用 · 1s/)).toBeInTheDocument();

    fireEvent.change(screen.getByLabelText(/补充说明（最多/), {
      target: { value: "已通过官方渠道恢复登录，请沿用已有文件。" },
    });
    fireEvent.click(screen.getByRole("button", { name: "处理后继续" }));

    await waitFor(() => expect(apiFetchMock).toHaveBeenCalledOnce());
    expect(apiFetchMock).toHaveBeenCalledWith(
      "/api/workspaces/spud-lab/issues/issue-1/turns/turn-1/retry",
      {
        method: "POST",
        body: {
          resume: true,
          note: "已通过官方渠道恢复登录，请沿用已有文件。",
        },
      },
    );
    expect(apiUploadMock).not.toHaveBeenCalled();
  });

  it("全新重试需要勾选确认目录后果", async () => {
    apiFetchMock.mockResolvedValue(detail);
    render(
      <Wrapper>
        <InterventionPanel
          slug="spud-lab"
          detail={detail}
          turn={turn}
          run={run}
          canRetry
          onRefresh={vi.fn()}
        />
      </Wrapper>,
    );
    fireEvent.click(screen.getByRole("button", { name: /为什么停了？/ }));
    expect(screen.queryByText(/job_detail code 38/)).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "全新重试" }));

    expect(apiFetchMock).not.toHaveBeenCalled();
    expect(
      screen.getByRole("dialog", { name: "清空本次运行目录并重试？" }),
    ).toBeInTheDocument();
    const confirm = screen.getByRole("button", {
      name: "清空运行目录并重试",
    });
    expect(confirm).toBeDisabled();

    fireEvent.click(
      screen.getByRole("checkbox", {
        name: /本次运行目录将被清空/,
      }),
    );
    fireEvent.click(confirm);
    await waitFor(() =>
      expect(apiFetchMock).toHaveBeenCalledWith(expect.any(String), {
        method: "POST",
        body: { resume: false, note: "" },
      }),
    );
  });

  it("无权限时不展示虚假的可操作入口", () => {
    render(
      <Wrapper>
        <InterventionPanel
          slug="spud-lab"
          detail={detail}
          turn={turn}
          run={run}
          canRetry={false}
          onRefresh={vi.fn()}
        />
      </Wrapper>,
    );
    expect(
      screen.getByText("只有任务创建者或管理员可以处理并重试这一棒。"),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "处理后继续" }),
    ).not.toBeInTheDocument();
  });
});
