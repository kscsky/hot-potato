import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type {
  Citation,
  CitationsResponse,
  IssueDetail,
  Run,
} from "@/lib/api/types";
import { KnowledgePanel } from "./knowledge-panel";

const { apiFetchMock, useRunCitationsMock, useMeMock } = vi.hoisted(() => ({
  apiFetchMock: vi.fn(),
  useRunCitationsMock: vi.fn(),
  useMeMock: vi.fn(),
}));

vi.mock("@/lib/api/client", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/api/client")>()),
  apiFetch: apiFetchMock,
}));
vi.mock("@/lib/auth/use-me", () => ({ useMe: useMeMock }));
vi.mock("@/lib/hooks/platform", () => ({
  useRunCitations: useRunCitationsMock,
}));

const run: Run = {
  id: "run-1",
  issue_id: "issue-1",
  turn_id: "turn-1",
  agent_id: "agent-1",
  runtime_id: "runtime-1",
  runtime_name: "本机",
  status: "succeeded",
  attempt: 1,
  max_attempts: 1,
  error_code: "",
  error_message: "",
  started_at: "2026-11-24T08:00:00Z",
  finished_at: "2026-11-24T08:05:00Z",
  sandbox_kind: "none",
  sandbox_ref: "",
  created_at: "2026-11-24T07:59:59Z",
};

const detail: IssueDetail = {
  issue: {
    id: "issue-1",
    workspace_id: "workspace-1",
    title: "整理发布规范",
    description: "把发布和回滚经验整理成团队规范。",
    status: "done",
    created_by: "user-1",
    created_at: "2026-11-24T07:00:00Z",
    updated_at: "2026-11-24T08:05:00Z",
  },
  turns: [],
  current_turn_id: "turn-1",
  latest_run: run,
  latest_handoff: null,
  activities: [],
};

const retrieval: CitationsResponse["retrieval"] = {
  version: 1,
  query: "整理发布规范\n把发布和回滚经验整理成团队规范。\n核对上一棒摘要",
  sources: [
    { source: "issue_title", text: "整理发布规范", included: true },
    {
      source: "issue_description",
      text: "把发布和回滚经验整理成团队规范。",
      included: true,
    },
    { source: "turn_brief", text: "核对发布步骤", included: true },
    { source: "previous_summary", text: "上一棒已核对回滚", included: true },
  ],
  mode: "hybrid",
  effective_mode: "hybrid",
  model: "text-embedding-v4",
  dims: 1024,
  threshold: 0.55,
  candidate_limit: 20,
  result_limit: 5,
  character_budget: 12000,
  selected_count: 1,
  filtered_count: 0,
  candidates: [
    {
      entry_id: "entry-1",
      chunk_id: "chunk-1",
      title: "发布必须附带回滚步骤",
      content: "每次发布都要写明回滚步骤和验证方式。",
      semantic_score: 0.81,
      keyword_score: 3.2,
      keyword_quality: 2,
      matched_terms: ["发布", "回滚"],
      collision_terms: [],
      exact_match: false,
      rrf_score: 0.0323,
      semantic_rank: 1,
      keyword_rank: 1,
      rank: 1,
      decision: "injected",
      reason: "passed_relevance_and_budget",
    },
  ],
};

function citation(overrides: Partial<Citation> = {}): Citation {
  return {
    entry_id: "entry-1",
    chunk_id: "chunk-1",
    label: "M1",
    title: "发布必须附带回滚步骤",
    score: 0.81,
    semantic_score: 0.81,
    keyword_score: 3.2,
    rrf_score: 0.0323,
    cited: false,
    effective_cited: false,
    review_state: "unreviewed",
    reviewed_by: null,
    reviewed_by_name: "",
    reviewed_at: null,
    mention_count: 1,
    mention_excerpts: ["发布时应遵循 [M1] 的回滚步骤。"],
    needs_review: true,
    created_at: "2026-11-24T08:05:00Z",
    ...overrides,
  };
}

function mockCitations(
  value: Citation,
  structuredCitations: string[],
): CitationsResponse {
  const response = {
    citations: [value],
    retrieval,
    structured_citations: structuredCitations,
  };
  useRunCitationsMock.mockReturnValue({
    data: response,
    isPending: false,
    isError: false,
    refetch: vi.fn(),
  });
  return response;
}

function renderPanel() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={client}>
      <KnowledgePanel
        slug="spud-lab"
        detail={detail}
        canManage
        onRefresh={vi.fn()}
      />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  vi.clearAllMocks();
  useMeMock.mockReturnValue({ data: { user: { id: "user-1" } } });
});

describe("KnowledgePanel citation trust", () => {
  it("shows all task query sources and requires confirmation before aligning a missing citation", async () => {
    const user = userEvent.setup();
    const response = mockCitations(citation(), []);
    apiFetchMock.mockResolvedValue(response);
    renderPanel();

    expect(screen.getByText("引用登记待核验")).toBeInTheDocument();
    expect(screen.getByText(/有效引用 0 条/)).toBeInTheDocument();
    await user.click(screen.getByText("查看这次检索的输入、分数与过滤原因"));
    expect(screen.getByText("任务标题")).toBeInTheDocument();
    expect(screen.getByText("任务描述")).toBeInTheDocument();
    expect(screen.getByText("当前棒 brief")).toBeInTheDocument();
    expect(screen.getByText("上一棒摘要")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "核验并登记引用" }));
    const align = screen.getByRole("button", { name: "登记 M1 引用" });
    expect(align).toBeDisabled();
    await user.click(screen.getByLabelText(/确认摘要中的 \[M1\] 指向上述知识/));
    expect(align).toBeEnabled();
    await user.click(align);

    await waitFor(() => {
      expect(apiFetchMock).toHaveBeenCalledWith(
        "/api/workspaces/spud-lab/runs/run-1/citations/entry-1/review",
        {
          method: "PUT",
          body: { decision: "aligned", confirmed: true },
        },
      );
    });
  });

  it("can preserve a mismatched mention as context only", async () => {
    const user = userEvent.setup();
    const response = mockCitations(citation(), []);
    apiFetchMock.mockResolvedValue(response);
    renderPanel();

    await user.click(screen.getByRole("button", { name: "保留为仅带入" }));
    await waitFor(() => {
      expect(apiFetchMock).toHaveBeenCalledWith(
        "/api/workspaces/spud-lab/runs/run-1/citations/entry-1/review",
        {
          method: "PUT",
          body: { decision: "context_only", confirmed: false },
        },
      );
    });
  });

  it("does not add a review step when summary mentions and structured citations agree", () => {
    mockCitations(
      citation({
        cited: true,
        effective_cited: true,
        needs_review: false,
      }),
      ["M1"],
    );
    renderPanel();

    expect(screen.getByText(/有效引用 1 条/)).toBeInTheDocument();
    expect(screen.queryByText("引用登记待核验")).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "核验并登记引用" }),
    ).not.toBeInTheDocument();
    expect(screen.getByText("模型已引用")).toBeInTheDocument();
  });
});
