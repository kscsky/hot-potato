import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { KnowledgeEntry } from "@/lib/api/types";
import KnowledgePage from "./page";

const {
  apiFetchMock,
  useKnowledgeMock,
  useKnowledgeIndexStatusMock,
  useKnowledgeModelProfilesMock,
  useKnowledgeCitationsMock,
  useMeMock,
} = vi.hoisted(() => ({
  apiFetchMock: vi.fn(),
  useKnowledgeMock: vi.fn(),
  useKnowledgeIndexStatusMock: vi.fn(),
  useKnowledgeModelProfilesMock: vi.fn(),
  useKnowledgeCitationsMock: vi.fn(),
  useMeMock: vi.fn(),
}));

vi.mock("next/navigation", () => ({
  useParams: () => ({ workspace: "spud-lab" }),
}));
vi.mock("@/lib/api/client", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/lib/api/client")>();
  return { ...actual, apiFetch: apiFetchMock };
});
vi.mock("@/lib/auth/use-me", () => ({ useMe: useMeMock }));
vi.mock("@/lib/hooks/platform", () => ({ useKnowledge: useKnowledgeMock }));
vi.mock("@/lib/hooks/platform-v2", () => ({
  useKnowledgeIndexStatus: useKnowledgeIndexStatusMock,
}));
vi.mock("@/lib/hooks/knowledge", () => ({
  useKnowledgeModelProfiles: useKnowledgeModelProfilesMock,
  useKnowledgeCitations: useKnowledgeCitationsMock,
}));

function entry(overrides: Partial<KnowledgeEntry> = {}): KnowledgeEntry {
  return {
    id: "entry-1",
    title: "发布必须附带回滚步骤",
    body: "每次发布都要写明回滚步骤和验证方式。",
    kind: "release",
    source_kind: "manual",
    source_issue_id: null,
    source_run_id: null,
    created_by: "user-1",
    created_by_name: "陈默",
    citation_count: 0,
    published_at: null,
    archived_at: null,
    created_at: "2026-11-24T08:00:00Z",
    updated_at: "2026-11-24T08:00:00Z",
    index_status: "disabled",
    index_error: "",
    index_model: "",
    index_dims: 0,
    index_chunks: 0,
    embedded_chunks: 0,
    indexed_at: null,
    ...overrides,
  };
}

function renderPage() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={client}>
      <KnowledgePage />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  vi.clearAllMocks();
  useMeMock.mockReturnValue({
    data: {
      user: { id: "user-1" },
      memberships: [{ workspace_slug: "spud-lab", role: "owner" }],
    },
  });
  useKnowledgeMock.mockReturnValue({
    data: {
      entries: [entry()],
      counts: { all: 1, draft: 1, published: 0, archived: 0 },
      retrieval_mode: "browse",
      embedding_status: "disabled",
    },
    isPending: false,
    isError: false,
    refetch: vi.fn(),
  });
  useKnowledgeIndexStatusMock.mockReturnValue({
    data: {
      indexed: 0,
      pending: 0,
      failed: 0,
      model: "disabled",
      dims: 0,
      source: "",
    },
    isPending: false,
    isError: false,
  });
  useKnowledgeModelProfilesMock.mockReturnValue({
    data: { profiles: [] },
    isPending: false,
    isError: false,
    refetch: vi.fn(),
  });
  useKnowledgeCitationsMock.mockReturnValue({
    data: { citations: [] },
    isPending: false,
    isError: false,
    refetch: vi.fn(),
  });
});

describe("KnowledgePage", () => {
  it("publishes a draft through the real endpoint and explains consumption", async () => {
    const user = userEvent.setup();
    apiFetchMock.mockResolvedValue(
      entry({ published_at: "2026-11-24T09:00:00Z" }),
    );
    renderPage();

    expect(screen.getByRole("heading", { name: "知识库" })).toBeInTheDocument();
    expect(
      screen.getByText("待发布", { selector: ".kb4-tag" }),
    ).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "发布" }));

    await waitFor(() => {
      expect(apiFetchMock).toHaveBeenCalledWith(
        "/api/workspaces/spud-lab/knowledge/entry-1/publish",
        { method: "POST" },
      );
    });
    expect(
      await screen.findByText("知识已发布；配置向量模型后可建立语义索引。"),
    ).toBeInTheDocument();

    expect(screen.getByRole("dialog")).toBeInTheDocument();
    expect(screen.getByText("正式运行引用记录")).toBeInTheDocument();
    expect(
      screen.getByText(/预检会使用知识，但目前不单独生成引用记录/),
    ).toBeInTheDocument();
  });

  it("saves new knowledge as a draft without publishing it", async () => {
    const user = userEvent.setup();
    apiFetchMock.mockResolvedValue(entry());
    renderPage();

    await user.click(screen.getByRole("button", { name: "新建知识" }));
    await user.type(screen.getByLabelText("标题"), "数据库变更约定");
    await user.type(
      screen.getByLabelText("正文"),
      "先备份，再执行迁移，最后检查回滚路径。",
    );
    await user.click(screen.getByRole("button", { name: "保存草稿" }));

    await waitFor(() => {
      expect(apiFetchMock).toHaveBeenCalledWith(
        "/api/workspaces/spud-lab/knowledge",
        expect.objectContaining({
          method: "POST",
          body: expect.objectContaining({
            title: "数据库变更约定",
            published: false,
            kind: "lesson",
          }),
        }),
      );
    });
    expect(
      await screen.findByText("草稿已保存，不会进入索引或任务上下文。"),
    ).toBeInTheDocument();
  });

  it("requires a real model test before saving a configuration", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.click(screen.getByRole("button", { name: "检索与模型" }));
    await user.click(screen.getByRole("button", { name: "新增模型配置" }));

    const save = screen.getByRole("button", { name: "保存并启用" });
    expect(save).toBeDisabled();
    await user.type(screen.getByLabelText("API Key"), "workspace-secret-9f2a");
    apiFetchMock.mockResolvedValueOnce({
      ok: true,
      model: "text-embedding-v4",
      dims: 1024,
    });
    await user.click(screen.getByRole("button", { name: "测试连接与维度" }));
    expect(await screen.findByText(/1024 维验证通过/)).toBeInTheDocument();
    expect(save).toBeEnabled();

    apiFetchMock.mockResolvedValueOnce({
      profile: {
        id: "profile-1",
        provider: "aliyun",
        base_url: "https://dashscope.aliyuncs.com/compatible-mode/v1",
        model: "text-embedding-v4",
        dims: 1024,
        api_key_hint: "9f2a",
        active: false,
        last_tested_at: "2026-11-24T09:00:00Z",
        last_test_error: "",
        created_at: "2026-11-24T09:00:00Z",
        updated_at: "2026-11-24T09:00:00Z",
      },
    });
    await user.click(save);
    await waitFor(() => {
      expect(apiFetchMock).toHaveBeenLastCalledWith(
        "/api/workspaces/spud-lab/knowledge/model-profiles",
        expect.objectContaining({
          method: "POST",
          body: expect.objectContaining({
            api_key: "workspace-secret-9f2a",
            dims: 1024,
          }),
        }),
      );
    });
    expect(
      await screen.findByText("text-embedding-v4 已保存。"),
    ).toBeInTheDocument();
  });

  it("retains the published body and retries a failed index from the detail drawer", async () => {
    const user = userEvent.setup();
    const failed = entry({
      published_at: "2026-11-24T09:00:00Z",
      index_status: "failed",
      index_error: "embedding 服务暂时不可用",
      index_chunks: 2,
    });
    useKnowledgeMock.mockReturnValue({
      data: {
        entries: [failed],
        counts: { all: 1, draft: 0, published: 1, archived: 0 },
        retrieval_mode: "browse",
        embedding_status: "degraded",
      },
      isPending: false,
      isError: false,
      refetch: vi.fn(),
    });
    apiFetchMock.mockResolvedValue(
      entry({
        ...failed,
        index_status: "indexed",
        index_error: "",
        index_model: "text-embedding-v4",
        index_dims: 1024,
        embedded_chunks: 2,
        indexed_at: "2026-11-24T09:05:00Z",
      }),
    );
    renderPage();

    await user.click(screen.getByRole("button", { name: failed.title }));
    expect(screen.getByText("正文与索引是两件事")).toBeInTheDocument();
    expect(screen.getByText("embedding 服务暂时不可用")).toBeInTheDocument();
    expect(screen.getAllByText(failed.body).length).toBeGreaterThan(0);

    await user.click(screen.getByRole("button", { name: "重试生成向量" }));
    await waitFor(() => {
      expect(apiFetchMock).toHaveBeenCalledWith(
        "/api/workspaces/spud-lab/knowledge/entry-1/index",
        { method: "POST" },
      );
    });
    expect(
      await screen.findByText("索引已恢复，正文分块现在可以参与检索。"),
    ).toBeInTheDocument();
    expect(screen.getAllByText(failed.body).length).toBeGreaterThan(0);
  });

  it("explains real search inputs, scores, thresholds, and filtered candidates", async () => {
    const user = userEvent.setup();
    const selected = entry({
      published_at: "2026-11-24T09:00:00Z",
      index_status: "indexed",
      index_model: "text-embedding-v4",
      index_dims: 1024,
      index_chunks: 1,
      embedded_chunks: 1,
    });
    const filtered = entry({
      id: "entry-2",
      title: "弱相关候选",
      body: "这条内容只有字面碰撞。",
      published_at: "2026-11-24T09:00:00Z",
      index_status: "indexed",
      index_model: "text-embedding-v4",
      index_dims: 1024,
      index_chunks: 1,
      embedded_chunks: 1,
    });
    useKnowledgeMock.mockReturnValue({
      data: {
        entries: [selected],
        counts: { all: 2, draft: 0, published: 2, archived: 0 },
        retrieval_mode: "hybrid",
        embedding_status: "ok",
        retrieval: {
          version: 1,
          query: "发布后如何回滚",
          sources: [
            { source: "search", text: "发布后如何回滚", included: true },
          ],
          mode: "hybrid",
          effective_mode: "hybrid",
          model: "text-embedding-v4",
          dims: 1024,
          threshold: 0.61,
          candidate_limit: 20,
          result_limit: 5,
          character_budget: 12000,
          selected_count: 1,
          filtered_count: 1,
          candidates: [
            {
              entry_id: selected.id,
              chunk_id: "chunk-1",
              title: selected.title,
              content: selected.body,
              semantic_score: 0.732,
              keyword_score: 4.2,
              keyword_quality: 2,
              matched_terms: ["发布", "回滚"],
              collision_terms: [],
              exact_match: false,
              rrf_score: 0.0323,
              semantic_rank: 1,
              keyword_rank: 1,
              rank: 1,
              decision: "selected",
              reason: "passed_relevance_and_budget",
            },
            {
              entry_id: filtered.id,
              chunk_id: "chunk-2",
              title: filtered.title,
              content: filtered.body,
              semantic_score: 0.42,
              keyword_score: 0.3,
              keyword_quality: 0,
              matched_terms: [],
              collision_terms: ["发"],
              exact_match: false,
              rrf_score: 0.0156,
              semantic_rank: 2,
              rank: 2,
              decision: "filtered",
              reason: "below_semantic_threshold",
            },
          ],
        },
      },
      isPending: false,
      isError: false,
      refetch: vi.fn(),
    });
    renderPage();

    await user.type(screen.getByLabelText("搜索知识库"), "发布后如何回滚");
    await user.click(screen.getByRole("button", { name: "搜索" }));

    expect(
      screen.getByRole("heading", { name: "这次检索，为什么是它？" }),
    ).toBeInTheDocument();
    expect(screen.getByText("手动搜索")).toBeInTheDocument();
    expect(screen.getByText("0.732")).toBeInTheDocument();
    expect(screen.getAllByText("门槛 0.61").length).toBeGreaterThan(0);
    expect(screen.getByText("RRF 第 1 名")).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "保存并启用" }),
    ).not.toBeInTheDocument();

    await user.click(screen.getByText("查看过滤原因"));
    expect(screen.getByText("低于语义相似度门槛")).toBeInTheDocument();
    expect(screen.getByText("弱相关候选")).toBeInTheDocument();
  });
});
