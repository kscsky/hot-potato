"use client";

import { useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useParams } from "next/navigation";
import {
  useEffect,
  useMemo,
  useState,
  type FormEvent,
  type ReactNode,
} from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type {
  CreateKnowledgeModelResponse,
  EmbeddingStatus,
  KnowledgeEntry,
  KnowledgeModelInput,
  KnowledgeModelProfile,
  KnowledgeModelTestResult,
  ReindexJob,
} from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { useKnowledge } from "@/lib/hooks/platform";
import { useKnowledgeIndexStatus } from "@/lib/hooks/platform-v2";
import {
  useKnowledgeCitations,
  useKnowledgeModelProfiles,
} from "@/lib/hooks/knowledge";
import { DangerConfirmDialog } from "@/components/ui/danger-confirm-dialog";
import { FormError } from "@/components/ui/form";
import {
  KnowledgeIndexBadge,
  KnowledgeIndexPanel,
  RetrievalTrace,
  TrustIcon,
} from "@/components/knowledge/trust-ui";
import { formatDateTime, relativeTime } from "@/lib/issues";
import { KnowledgeDrawer, KnowledgeIcon } from "./knowledge-ui";
import "./knowledge.css";

type View = "library" | "search" | "settings" | "configure";
type EntryStatus = "all" | "draft" | "published" | "archived";
type SearchMode = "hybrid" | "semantic" | "keyword";
type Provider = KnowledgeModelInput["provider"];
type EditorState = { entry: KnowledgeEntry | null };

const kindLabels: Record<KnowledgeEntry["kind"], string> = {
  convention: "协作规范",
  domain: "领域约定",
  release: "发布规范",
  lesson: "踩坑记录",
  incident: "故障处理",
};

const providerLabels: Record<Provider, string> = {
  aliyun: "阿里百炼",
  openai: "OpenAI",
  custom: "自定义兼容",
};

const providerMarks: Record<Provider, string> = {
  aliyun: "阿",
  openai: "O",
  custom: "兼",
};

const providerDefaults: Record<Provider, string> = {
  aliyun: "https://dashscope.aliyuncs.com/compatible-mode/v1",
  openai: "https://api.openai.com/v1",
  custom: "",
};

function statusOf(entry: KnowledgeEntry): Exclude<EntryStatus, "all"> {
  if (entry.archived_at) return "archived";
  return entry.published_at ? "published" : "draft";
}

function statusLabel(status: Exclude<EntryStatus, "all">) {
  return { draft: "待发布", published: "已发布", archived: "已归档" }[status];
}

function errorMessage(error: unknown, fallback: string) {
  return error instanceof ApiError ? error.message : fallback;
}

function KnowledgeTags({ entry }: { entry: KnowledgeEntry }) {
  const status = statusOf(entry);
  return (
    <>
      <span className="kb4-tag kind">{kindLabels[entry.kind]}</span>
      <span className={`kb4-tag ${status}`}>{statusLabel(status)}</span>
    </>
  );
}

function KeyValue({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div>
      <span>{label}</span>
      <strong>{children}</strong>
    </div>
  );
}

function ModelCard({
  status,
  active,
  draftCount,
  publishedCount,
  canManage,
  loading,
  error,
  onSettings,
  onConfigure,
}: {
  status?: EmbeddingStatus;
  active?: KnowledgeModelProfile;
  draftCount: number;
  publishedCount: number;
  canManage: boolean;
  loading: boolean;
  error: boolean;
  onSettings: () => void;
  onConfigure: () => void;
}) {
  const configured = Boolean(status && status.model !== "disabled");
  const degraded = Boolean(
    active?.last_test_error || (status?.failed ?? 0) > 0,
  );
  const model = active?.model ?? status?.model;
  const dims = active?.dims ?? status?.dims;
  const provider = active
    ? providerLabels[active.provider]
    : status?.source === "environment"
      ? "环境默认配置"
      : "工作区模型配置";
  return (
    <section
      className={`kb4-model-card${!configured || degraded ? " warning" : ""}`}
    >
      <div className="kb4-model-head">
        <span>语义检索模型</span>
        <span className={`kb4-live${!configured || degraded ? " warn" : ""}`}>
          {loading
            ? "读取中"
            : error
              ? "状态未知"
              : !configured
                ? "等待配置"
                : degraded
                  ? "需要关注"
                  : active?.last_tested_at
                    ? "连接已验证"
                    : "已配置"}
        </span>
      </div>
      <div className="kb4-model-name">
        {configured ? model : "关键词检索可用"}
      </div>
      <p className="kb4-model-provider">
        {configured
          ? `${provider} · OpenAI 兼容接口`
          : "配置 OpenAI 兼容的 embedding 服务，即可启用语义能力。"}
      </p>
      <div className="kb4-model-stats">
        {configured ? (
          <div>
            <span>向量维度</span>
            <strong>{dims} 维</strong>
          </div>
        ) : null}
        <div>
          <span>{configured ? "有效向量分块" : "当前检索"}</span>
          <strong>
            {configured ? (status?.indexed ?? 0) : "PostgreSQL 关键词"}
          </strong>
        </div>
        <div>
          <span>已发布知识</span>
          <strong>{publishedCount} 条</strong>
        </div>
        <div>
          <span>待发布草稿</span>
          <strong>{draftCount} 条 · 未入索引</strong>
        </div>
        {configured ? (
          <div>
            <span>待处理 / 失败分块</span>
            <strong>
              {status?.pending ?? 0} / {status?.failed ?? 0}
            </strong>
          </div>
        ) : null}
      </div>
      {canManage ? (
        <button
          className="kb4-model-button"
          type="button"
          onClick={configured ? onSettings : onConfigure}
        >
          {configured ? "管理检索与模型" : "配置向量模型"}
          <KnowledgeIcon name="arrow" />
        </button>
      ) : null}
    </section>
  );
}

function ReindexPanel({
  job,
  activeModel,
}: {
  job: ReindexJob;
  activeModel: string;
}) {
  const running = job.status === "queued" || job.status === "running";
  const progress =
    job.total > 0 ? Math.round((job.processed / job.total) * 100) : 0;
  return (
    <section className="kb4-panel" aria-live="polite">
      <div className="kb4-panel-head">
        <div>
          <h2>{running ? "正在重建索引" : "最近一次索引重建"}</h2>
          <p>{job.model} · 处理单位是知识分块，不是知识条目</p>
        </div>
        <span
          className={`kb4-tag ${running ? "draft" : job.status === "done" ? "published" : "archived"}`}
        >
          {running ? `${progress}%` : job.status === "done" ? "已完成" : "失败"}
        </span>
      </div>
      <div
        className="kb4-progress"
        role="progressbar"
        aria-label="索引重建进度"
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={progress}
      >
        <span style={{ width: `${progress}%` }} />
      </div>
      <div className="kb4-progress-meta">
        <span>
          已处理 {job.processed} / {job.total} 个分块
        </span>
        <span>失败 {job.failed}</span>
      </div>
      <div className="kb4-kv" style={{ marginTop: 18 }}>
        <KeyValue label="任务状态">{job.status}</KeyValue>
        <KeyValue label="当前在线检索">
          {job.activate_on_complete && running
            ? `仍使用 ${activeModel}`
            : job.model}
        </KeyValue>
        {job.error ? <KeyValue label="错误">{job.error}</KeyValue> : null}
      </div>
      <p className="kb4-panel-sub">
        {job.activate_on_complete
          ? "全部分块成功后才会启用目标模型；失败时继续使用原配置。"
          : "重建只处理已发布知识，草稿和归档内容不会进入索引。"}
      </p>
    </section>
  );
}

export default function KnowledgePage() {
  const params = useParams<{ workspace: string }>();
  const slug = params.workspace;
  const me = useMe();
  const queryClient = useQueryClient();
  const membership = me.data?.memberships.find(
    (item) => item.workspace_slug === slug,
  );
  const canManage =
    membership?.role === "owner" || membership?.role === "admin";
  const isViewer = membership?.role === "viewer";

  const [view, setView] = useState<View>("library");
  const [statusFilter, setStatusFilter] = useState<EntryStatus>("all");
  const [search, setSearch] = useState("");
  const [appliedSearch, setAppliedSearch] = useState("");
  const [searchMode, setSearchMode] = useState<SearchMode>("hybrid");
  const indexStatus = useKnowledgeIndexStatus(slug);
  const models = useKnowledgeModelProfiles(slug);
  const profiles = useMemo(() => models.data?.profiles ?? [], [models.data]);
  const activeProfile = profiles.find((profile) => profile.active);
  const semanticConfigured = Boolean(
    indexStatus.data && indexStatus.data.model !== "disabled",
  );
  const effectiveSearchMode: SearchMode = semanticConfigured
    ? searchMode
    : "keyword";
  const knowledge = useKnowledge(
    slug,
    appliedSearch,
    effectiveSearchMode,
    appliedSearch ? "published" : statusFilter,
  );
  const entries = useMemo(
    () => knowledge.data?.entries ?? [],
    [knowledge.data],
  );
  const counts = knowledge.data?.counts ?? {
    all: 0,
    draft: 0,
    published: 0,
    archived: 0,
  };
  const latestJob = indexStatus.data?.latest_job;

  const [selected, setSelected] = useState<KnowledgeEntry | null>(null);
  const citations = useKnowledgeCitations(slug, selected?.id ?? null);
  const [editor, setEditor] = useState<EditorState | null>(null);
  const [editTitle, setEditTitle] = useState("");
  const [editBody, setEditBody] = useState("");
  const [editKind, setEditKind] = useState<KnowledgeEntry["kind"]>("lesson");
  const [archiveFor, setArchiveFor] = useState<KnowledgeEntry | null>(null);
  const [deleteProfile, setDeleteProfile] =
    useState<KnowledgeModelProfile | null>(null);

  const [provider, setProvider] = useState<Provider>("aliyun");
  const [baseURL, setBaseURL] = useState(providerDefaults.aliyun);
  const [modelName, setModelName] = useState("text-embedding-v4");
  const [dimensions, setDimensions] = useState(1024);
  const [apiKey, setAPIKey] = useState("");
  const [modelTest, setModelTest] = useState<{
    signature: string;
    result: KnowledgeModelTestResult;
  } | null>(null);

  const [busy, setBusy] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [editorError, setEditorError] = useState<string | null>(null);
  const [toast, setToast] = useState<string | null>(null);

  const modelInput: KnowledgeModelInput = {
    provider,
    base_url: baseURL,
    model: modelName,
    dims: dimensions,
    api_key: apiKey,
  };
  const modelSignature = JSON.stringify([
    provider,
    baseURL.trim(),
    modelName.trim(),
    dimensions,
    apiKey,
  ]);

  useEffect(() => {
    if (!toast) return;
    const timer = window.setTimeout(() => setToast(null), 5000);
    return () => window.clearTimeout(timer);
  }, [toast]);

  function workspacePath(suffix: string) {
    return `/api/workspaces/${encodeURIComponent(slug)}${suffix}`;
  }

  async function refreshKnowledge() {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: ["knowledge", slug] }),
      queryClient.invalidateQueries({ queryKey: ["knowledge-index", slug] }),
      queryClient.invalidateQueries({ queryKey: ["knowledge-models", slug] }),
      queryClient.invalidateQueries({
        queryKey: ["knowledge-citations", slug],
      }),
    ]);
  }

  function canEdit(entry: KnowledgeEntry) {
    return canManage || entry.created_by === me.data?.user.id;
  }

  function openCreate() {
    setEditor({ entry: null });
    setEditTitle("");
    setEditBody("");
    setEditKind("lesson");
    setEditorError(null);
  }

  function openEdit(entry: KnowledgeEntry) {
    setSelected(null);
    setEditor({ entry });
    setEditTitle(entry.title);
    setEditBody(entry.body);
    setEditKind(entry.kind);
    setEditorError(null);
  }

  async function saveEntry(publish: boolean) {
    if (!editor) return;
    setBusy("save-entry");
    setEditorError(null);
    try {
      const existing = editor.entry;
      const path = existing
        ? workspacePath(`/knowledge/${encodeURIComponent(existing.id)}`)
        : workspacePath("/knowledge");
      const saved = await apiFetch<KnowledgeEntry>(path, {
        method: existing ? "PATCH" : "POST",
        body: {
          title: editTitle,
          body: editBody,
          kind: editKind,
          published: existing ? undefined : publish,
        },
      });
      let result = saved;
      if (existing && publish && !existing.published_at) {
        result = await apiFetch<KnowledgeEntry>(
          workspacePath(
            `/knowledge/${encodeURIComponent(existing.id)}/publish`,
          ),
          { method: "POST" },
        );
      }
      await refreshKnowledge();
      setEditor(null);
      setSelected(result.published_at ? result : null);
      setToast(
        !result.published_at
          ? "草稿已保存，不会进入索引或任务上下文。"
          : result.index_status === "indexed"
            ? "正文已发布，向量索引已校验并开放检索。"
            : result.index_status === "failed"
              ? "正文已保存并发布，但索引失败；可在详情中直接重试。"
              : result.index_status === "disabled"
                ? "正文已发布；当前使用关键词检索，配置模型后可建立语义索引。"
                : "正文已发布，索引仍在处理中。",
      );
    } catch (err) {
      setEditorError(errorMessage(err, "保存失败，请重试。"));
    } finally {
      setBusy(null);
    }
  }

  async function publishEntry(entry: KnowledgeEntry) {
    setBusy(`publish-${entry.id}`);
    setError(null);
    try {
      const published = await apiFetch<KnowledgeEntry>(
        workspacePath(`/knowledge/${encodeURIComponent(entry.id)}/publish`),
        { method: "POST" },
      );
      await refreshKnowledge();
      setSelected(published);
      setToast(
        published.index_status === "indexed"
          ? "知识已发布，索引已开放检索。"
          : published.index_status === "failed"
            ? "正文已发布，但索引失败；可直接重试，无需重新填写。"
            : published.index_status === "disabled"
              ? "知识已发布；配置向量模型后可建立语义索引。"
              : "知识已发布，索引仍在处理中。",
      );
    } catch (err) {
      setError(errorMessage(err, "发布失败，请重试。"));
    } finally {
      setBusy(null);
    }
  }

  async function retryIndex(entry: KnowledgeEntry) {
    setBusy(`index-${entry.id}`);
    setError(null);
    try {
      const indexed = await apiFetch<KnowledgeEntry>(
        workspacePath(`/knowledge/${encodeURIComponent(entry.id)}/index`),
        { method: "POST" },
      );
      await refreshKnowledge();
      setSelected(indexed);
      setToast(
        indexed.index_status === "indexed"
          ? "索引已恢复，正文分块现在可以参与检索。"
          : "正文仍然保留；本次索引未成功，请根据错误信息处理后重试。",
      );
    } catch (err) {
      setError(errorMessage(err, "索引重试失败，正文仍然保留。"));
    } finally {
      setBusy(null);
    }
  }

  async function archiveEntry(entry: KnowledgeEntry) {
    setBusy("archive");
    setError(null);
    try {
      await apiFetch(
        workspacePath(`/knowledge/${encodeURIComponent(entry.id)}/archive`),
        { method: "POST" },
      );
      await refreshKnowledge();
      setArchiveFor(null);
      setSelected(null);
      setToast("知识已归档；历史任务引用仍然保留。 ");
    } catch (err) {
      setError(errorMessage(err, "归档失败，请重试。"));
    } finally {
      setBusy(null);
    }
  }

  async function testSavedModel(profile: KnowledgeModelProfile) {
    setBusy(`test-${profile.id}`);
    setError(null);
    try {
      const result = await apiFetch<KnowledgeModelTestResult>(
        workspacePath(
          `/knowledge/model-profiles/${encodeURIComponent(profile.id)}/test`,
        ),
        { method: "POST" },
      );
      setToast(`连接成功：${result.model} · ${result.dims} 维。`);
      await queryClient.invalidateQueries({
        queryKey: ["knowledge-models", slug],
      });
    } catch (err) {
      setError(errorMessage(err, "模型连接测试失败。"));
      await queryClient.invalidateQueries({
        queryKey: ["knowledge-models", slug],
      });
    } finally {
      setBusy(null);
    }
  }

  async function rebuildIndex() {
    setBusy("reindex");
    setError(null);
    try {
      await apiFetch(workspacePath("/knowledge/reindex"), {
        method: "POST",
        body: { confirm: true },
      });
      await queryClient.invalidateQueries({
        queryKey: ["knowledge-index", slug],
      });
      setToast("索引重建已开始；只处理已发布知识。 ");
    } catch (err) {
      setError(errorMessage(err, "无法开始重建索引。"));
    } finally {
      setBusy(null);
    }
  }

  async function activateModel(profile: KnowledgeModelProfile) {
    setBusy(`activate-${profile.id}`);
    setError(null);
    try {
      await apiFetch(
        workspacePath(
          `/knowledge/model-profiles/${encodeURIComponent(profile.id)}/activate`,
        ),
        { method: "POST" },
      );
      await refreshKnowledge();
      setToast(`已开始为 ${profile.model} 独立重建索引，完成后自动切换。`);
    } catch (err) {
      setError(errorMessage(err, "无法启用这个模型配置。"));
    } finally {
      setBusy(null);
    }
  }

  async function removeModel(profile: KnowledgeModelProfile) {
    setBusy("delete-profile");
    setError(null);
    try {
      await apiFetch(
        workspacePath(
          `/knowledge/model-profiles/${encodeURIComponent(profile.id)}`,
        ),
        { method: "DELETE" },
      );
      await queryClient.invalidateQueries({
        queryKey: ["knowledge-models", slug],
      });
      setDeleteProfile(null);
      setToast("未使用的模型配置已删除。 ");
    } catch (err) {
      setError(errorMessage(err, "删除模型配置失败。"));
    } finally {
      setBusy(null);
    }
  }

  async function testModel() {
    setBusy("test-new-model");
    setError(null);
    setModelTest(null);
    try {
      const result = await apiFetch<KnowledgeModelTestResult>(
        workspacePath("/knowledge/model-profiles/test"),
        { method: "POST", body: modelInput },
      );
      setModelTest({ signature: modelSignature, result });
    } catch (err) {
      setError(errorMessage(err, "模型连接或维度校验失败。"));
    } finally {
      setBusy(null);
    }
  }

  async function createModel(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (modelTest?.signature !== modelSignature) return;
    setBusy("create-model");
    setError(null);
    try {
      const response = await apiFetch<CreateKnowledgeModelResponse>(
        workspacePath("/knowledge/model-profiles"),
        { method: "POST", body: modelInput },
      );
      await refreshKnowledge();
      setAPIKey("");
      setModelTest(null);
      setView("settings");
      setToast(
        response.job
          ? `${response.profile.model} 已保存，正在重建索引；全部成功后自动启用。`
          : `${response.profile.model} 已保存。`,
      );
    } catch (err) {
      setError(errorMessage(err, "保存模型配置失败。"));
    } finally {
      setBusy(null);
    }
  }

  function submitSearch(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const query = search.trim();
    setAppliedSearch(query);
    setView(query ? "search" : "library");
  }

  function clearSearch() {
    setSearch("");
    setAppliedSearch("");
    setView("library");
  }

  function go(next: View) {
    setView(next);
    setError(null);
    if (next !== "library" && next !== "search") {
      setSelected(null);
      setEditor(null);
    }
  }

  const activeModelName =
    activeProfile?.model ??
    (indexStatus.data?.model !== "disabled"
      ? indexStatus.data?.model
      : "关键词检索") ??
    "关键词检索";

  function renderModelCard() {
    return (
      <ModelCard
        status={indexStatus.data}
        active={activeProfile}
        draftCount={counts.draft}
        publishedCount={counts.published}
        canManage={canManage}
        loading={indexStatus.isPending || models.isPending}
        error={indexStatus.isError}
        onSettings={() => go("settings")}
        onConfigure={() => go("configure")}
      />
    );
  }

  function renderHeader() {
    return (
      <div className="kb4-header">
        <div>
          <h1>知识库</h1>
          <p>
            {appliedSearch
              ? "检索已发布知识，并追溯到来源任务与真实运行引用。"
              : "把任务里验证过的经验，变成下一次接力能检索、能引用的团队知识。"}
          </p>
        </div>
        <div className="kb4-actions">
          <button
            className="btn btn-secondary"
            type="button"
            onClick={() => go("settings")}
          >
            <KnowledgeIcon name="settings" />
            检索与模型
          </button>
          {!isViewer ? (
            <button
              className="btn btn-primary"
              type="button"
              onClick={openCreate}
            >
              <KnowledgeIcon name="plus" />
              新建知识
            </button>
          ) : null}
        </div>
      </div>
    );
  }

  function renderEntry(entry: KnowledgeEntry) {
    const status = statusOf(entry);
    const editable = canEdit(entry) && status !== "archived";
    return (
      <article className="kb4-entry" data-status={status} key={entry.id}>
        <div className="kb4-entry-top">
          <KnowledgeTags entry={entry} />
          <KnowledgeIndexBadge entry={entry} />
          {editable ? (
            <div className="kb4-entry-ops">
              {status === "draft" ? (
                <button
                  className="kb4-mini-button publish"
                  type="button"
                  disabled={busy !== null}
                  onClick={() => void publishEntry(entry)}
                >
                  {busy === `publish-${entry.id}` ? "发布中…" : "发布"}
                </button>
              ) : null}
              {entry.index_status === "failed" ? (
                <button
                  className="kb4-mini-button publish"
                  type="button"
                  disabled={busy !== null}
                  onClick={() => void retryIndex(entry)}
                >
                  {busy === `index-${entry.id}` ? "重试中…" : "重试索引"}
                </button>
              ) : null}
              <button
                className="kb4-mini-button"
                type="button"
                onClick={() => openEdit(entry)}
              >
                编辑
              </button>
            </div>
          ) : null}
        </div>
        <button
          className="kb4-entry-title"
          type="button"
          onClick={() => setSelected(entry)}
        >
          {entry.title}
        </button>
        <p className="kb4-entry-excerpt">{entry.body}</p>
        <div className="kb4-entry-meta">
          <span>
            来源{" "}
            {entry.source_issue_id ? (
              <Link href={`/w/${slug}/issues/${entry.source_issue_id}`}>
                {entry.source_kind === "run" ? "任务运行" : "任务沉淀"}
              </Link>
            ) : (
              "手动创建"
            )}
          </span>
          <span>被引用 {entry.citation_count} 次</span>
          <span>
            {entry.created_by_name || "系统"} · {relativeTime(entry.updated_at)}
          </span>
          <button
            className="kb4-text-link open"
            type="button"
            onClick={() => setSelected(entry)}
          >
            查看全文与引用 →
          </button>
        </div>
      </article>
    );
  }

  function renderLibrary() {
    const searchDegraded =
      Boolean(appliedSearch) && knowledge.data?.embedding_status === "degraded";
    return (
      <section>
        {renderHeader()}
        <div className="kb5-chain-note">
          <span className="kb5-chain-icon">
            <TrustIcon name="shield" />
          </span>
          <div>
            <strong>知识不是一段被默默注入的文本。</strong>
            <p>
              正文保存、向量索引、任务召回、模型引用分别留证；任何一步未完成，都不会伪装成“已使用”。
            </p>
          </div>
        </div>
        {!semanticConfigured && !indexStatus.isPending ? (
          <div className="kb4-notice">
            <KnowledgeIcon name="alert" />
            <div>
              <strong>还没有可用的工作区向量模型。</strong>
              当前仍可记录知识并使用关键词检索；配置模型后，预检与正式执行也会使用语义召回。
            </div>
            {canManage ? (
              <button
                className="btn btn-secondary"
                type="button"
                onClick={() => go("configure")}
              >
                去配置
              </button>
            ) : null}
          </div>
        ) : null}
        {searchDegraded ? (
          <div className="kb4-notice">
            <KnowledgeIcon name="alert" />
            <div>
              <strong>向量服务本次不可用，已降级为关键词检索。</strong>
              知识正文与已有索引没有丢失；新发布会排队补索引，任务执行不会被检索故障阻断。
            </div>
          </div>
        ) : null}
        <div className="kb4-search-shell">
          <form className="kb4-search" role="search" onSubmit={submitSearch}>
            <KnowledgeIcon name="search" />
            <input
              type="search"
              value={search}
              onChange={(event) => setSearch(event.target.value)}
              aria-label="搜索知识库"
              placeholder="搜索规范、决策或踩坑记录，例如：发布后出问题怎么回退"
            />
            <button className="btn btn-primary" type="submit">
              搜索
            </button>
          </form>
          <div className="kb4-search-meta">
            <div className="kb4-segmented" role="group" aria-label="检索方式">
              {(["hybrid", "semantic", "keyword"] as SearchMode[]).map(
                (mode) => (
                  <button
                    type="button"
                    key={mode}
                    aria-pressed={effectiveSearchMode === mode}
                    disabled={mode !== "keyword" && !semanticConfigured}
                    onClick={() => setSearchMode(mode)}
                  >
                    {
                      { hybrid: "混合", semantic: "语义", keyword: "关键词" }[
                        mode
                      ]
                    }
                  </button>
                ),
              )}
            </div>
            <span>
              {appliedSearch
                ? `实际检索：${{ hybrid: "混合召回", semantic: "语义召回", keyword: "关键词检索", browse: "浏览" }[knowledge.data?.retrieval_mode ?? "browse"] ?? knowledge.data?.retrieval_mode}`
                : "检索只覆盖已发布知识；草稿经人工发布后才会进入任务上下文。"}
            </span>
          </div>
        </div>
        <div className="kb4-workspace">
          <div className="kb4-library">
            {!appliedSearch ? (
              <div className="kb4-filters" role="tablist" aria-label="知识状态">
                {(
                  ["all", "draft", "published", "archived"] as EntryStatus[]
                ).map((filter) => (
                  <button
                    type="button"
                    role="tab"
                    key={filter}
                    aria-selected={statusFilter === filter}
                    onClick={() => setStatusFilter(filter)}
                  >
                    {
                      {
                        all: "全部",
                        draft: "待发布",
                        published: "已发布",
                        archived: "已归档",
                      }[filter]
                    }
                    <span
                      className={`count${filter === "draft" && counts.draft > 0 ? " attention" : ""}`}
                    >
                      {counts[filter]}
                    </span>
                  </button>
                ))}
              </div>
            ) : null}
            <div className="kb4-list-heading">
              <strong>
                {appliedSearch
                  ? `“${appliedSearch}”`
                  : statusFilter === "all"
                    ? "最近更新"
                    : statusLabel(statusFilter)}
              </strong>
              <span>
                {knowledge.data
                  ? `${entries.length} 条${appliedSearch ? "命中" : "知识"}${appliedSearch ? " · 仅已发布" : ""}`
                  : "正在读取"}
              </span>
              {appliedSearch ? (
                <button
                  className="kb4-text-link"
                  type="button"
                  onClick={clearSearch}
                >
                  清除搜索
                </button>
              ) : null}
            </div>
            {knowledge.isPending ? (
              <div aria-busy="true">
                <div
                  className="kb4-skeleton"
                  style={{ height: 150, borderRadius: 14 }}
                />
                <div
                  className="kb4-skeleton"
                  style={{ height: 150, borderRadius: 14, marginTop: 12 }}
                />
              </div>
            ) : knowledge.isError ? (
              <div className="kb4-empty">
                <div>
                  <span className="kb4-empty-icon">
                    <KnowledgeIcon name="alert" />
                  </span>
                  <h2>知识库暂时加载失败</h2>
                  <p>
                    知识正文、任务引用和模型配置仍在。请重新读取，不要重复提交创建操作。
                  </p>
                  <div className="kb4-actions">
                    <button
                      className="btn btn-primary"
                      type="button"
                      onClick={() => void knowledge.refetch()}
                    >
                      重新加载
                    </button>
                  </div>
                </div>
              </div>
            ) : entries.length === 0 ? (
              <div className="kb4-empty">
                <div>
                  <span className="kb4-empty-icon">
                    <KnowledgeIcon name="book" />
                  </span>
                  <h2>
                    {appliedSearch
                      ? "没有匹配的已发布知识"
                      : counts.all === 0
                        ? "还没有知识条目"
                        : "这个状态下还没有知识"}
                  </h2>
                  <p>
                    {appliedSearch
                      ? "换一个关键词或检索方式。草稿与归档知识不会出现在搜索结果中。"
                      : "可以手动写一条规范，也可以从任务交接里提炼。发布后才会进入检索和任务上下文。"}
                  </p>
                  <div className="kb4-actions">
                    {appliedSearch ? (
                      <button
                        className="btn btn-secondary"
                        type="button"
                        onClick={clearSearch}
                      >
                        清除搜索
                      </button>
                    ) : !isViewer ? (
                      <button
                        className="btn btn-primary"
                        type="button"
                        onClick={openCreate}
                      >
                        新建知识
                      </button>
                    ) : null}
                  </div>
                </div>
              </div>
            ) : (
              <div className="kb4-entries">{entries.map(renderEntry)}</div>
            )}
          </div>
          <aside className="kb4-rail" aria-label="知识库运行状态">
            {renderModelCard()}
            <section className="kb4-rail-section">
              <h2 className="kb4-rail-title">知识如何进入下一次任务</h2>
              <ol className="kb4-flow">
                <li>
                  <strong>从已验收的任务提炼</strong>
                  保留结论、证据和原始任务来源。
                </li>
                <li>
                  <strong>由人编辑并发布</strong>
                  智能体只提交草稿，不直接污染团队知识。
                </li>
                <li>
                  <strong>预检与执行自动引用</strong>
                  语义与关键词混合召回，可回溯到本条知识。
                </li>
              </ol>
            </section>
          </aside>
        </div>
      </section>
    );
  }

  function renderSearch() {
    const retrieval = knowledge.data?.retrieval;
    return (
      <section>
        <button className="kb4-back" type="button" onClick={clearSearch}>
          <KnowledgeIcon name="back" />
          返回知识库
        </button>
        <div className="kb4-header">
          <div>
            <h1>这次检索，为什么是它？</h1>
            <p>
              把实际查询、候选分数和过滤决定摊开看。相关度不足的内容不会被静默塞给智能体。
            </p>
          </div>
        </div>
        <form className="kb4-search" role="search" onSubmit={submitSearch}>
          <KnowledgeIcon name="search" />
          <input
            type="search"
            value={search}
            onChange={(event) => setSearch(event.target.value)}
            aria-label="搜索知识库"
            placeholder="输入要复查的检索问题"
          />
          <button className="btn btn-primary" type="submit">
            重新检索
          </button>
        </form>
        <div className="kb4-search-meta">
          <div className="kb4-segmented" role="group" aria-label="检索方式">
            {(["hybrid", "semantic", "keyword"] as SearchMode[]).map((mode) => (
              <button
                type="button"
                key={mode}
                aria-pressed={effectiveSearchMode === mode}
                disabled={mode !== "keyword" && !semanticConfigured}
                onClick={() => setSearchMode(mode)}
              >
                {{ hybrid: "混合", semantic: "语义", keyword: "关键词" }[mode]}
              </button>
            ))}
          </div>
          <span>只返回当前工作区中符合本次检索条件的已发布知识。</span>
        </div>
        {knowledge.isPending ? (
          <div
            className="kb4-skeleton"
            style={{ height: 320, marginTop: 20, borderRadius: 14 }}
            aria-label="正在检索"
          />
        ) : knowledge.isError ? (
          <div className="kb4-notice danger" role="alert">
            <KnowledgeIcon name="alert" />
            <div>
              检索暂时失败。正文与已有索引未受影响。
              <button
                className="kb4-text-link"
                type="button"
                onClick={() => void knowledge.refetch()}
              >
                重试
              </button>
            </div>
          </div>
        ) : retrieval ? (
          <RetrievalTrace
            retrieval={retrieval}
            onOpenEntry={(id) => {
              const entry = entries.find((item) => item.id === id);
              if (entry) setSelected(entry);
            }}
          />
        ) : (
          <div className="kb4-empty">
            <div>
              <h2>这次检索没有返回解释轨迹</h2>
              <p>请重新检索；不要根据旧页面推断本次实际使用了哪些知识。</p>
            </div>
          </div>
        )}
      </section>
    );
  }

  function renderSettings() {
    const current = activeProfile;
    return (
      <section>
        <button
          className="kb4-back"
          type="button"
          onClick={() => go("library")}
        >
          <KnowledgeIcon name="back" />
          返回知识库
        </button>
        <div className="kb4-settings-head">
          <div>
            <h1 className="kb4-settings-title">检索与模型</h1>
            <p className="kb4-panel-sub">
              当前工作区的向量模型、索引和检索链路。密钥只在服务端保存。
            </p>
          </div>
          {canManage ? (
            <div className="kb4-actions">
              <button
                className="btn btn-primary"
                type="button"
                onClick={() => go("configure")}
              >
                <KnowledgeIcon name="plus" />
                新增模型配置
              </button>
            </div>
          ) : null}
        </div>
        {error ? (
          <div className="kb4-notice danger" role="alert">
            <KnowledgeIcon name="alert" />
            <div>{error}</div>
          </div>
        ) : null}
        {latestJob &&
        (latestJob.status === "queued" || latestJob.status === "running") ? (
          <div className="kb4-notice">
            <KnowledgeIcon name="refresh" />
            <div>
              <strong>正在重建索引，不影响现有任务。</strong>
              目标模型只有在全部分块成功后才会启用。
            </div>
          </div>
        ) : null}
        <div className="kb4-settings-grid">
          <div className="kb4-settings-stack">
            <section className="kb4-panel">
              <div className="kb4-panel-head">
                <div>
                  <h2>当前启用</h2>
                  <p>任务预检、正式执行和知识库搜索共用此配置。</p>
                </div>
                {current?.last_tested_at && !current.last_test_error ? (
                  <span className="kb4-verified">
                    <KnowledgeIcon name="check" />
                    连接已验证
                  </span>
                ) : null}
              </div>
              {current ? (
                <>
                  <div className="kb4-active-profile">
                    <span className="kb4-provider-mark">
                      {providerMarks[current.provider]}
                    </span>
                    <div>
                      <h3>{current.model}</h3>
                      <p>
                        {providerLabels[current.provider]} · {current.dims} 维 ·
                        API Key 尾号 •••• {current.api_key_hint || "未配置"}
                      </p>
                    </div>
                    <span className="kb4-tag published">使用中</span>
                  </div>
                  {current.last_test_error ? (
                    <p className="kb4-field-error">{current.last_test_error}</p>
                  ) : null}
                  {canManage ? (
                    <div className="kb4-inline-actions">
                      <button
                        className="btn btn-secondary"
                        type="button"
                        disabled={busy !== null}
                        onClick={() => void testSavedModel(current)}
                      >
                        {busy === `test-${current.id}` ? "测试中…" : "测试连接"}
                      </button>
                      <button
                        className="btn btn-secondary"
                        type="button"
                        disabled={busy !== null}
                        onClick={() => void rebuildIndex()}
                      >
                        <KnowledgeIcon name="refresh" />
                        {busy === "reindex" ? "提交中…" : "重建索引"}
                      </button>
                    </div>
                  ) : null}
                </>
              ) : semanticConfigured ? (
                <>
                  <div className="kb4-active-profile">
                    <span className="kb4-provider-mark">环</span>
                    <div>
                      <h3>{indexStatus.data?.model}</h3>
                      <p>
                        环境默认配置 · {indexStatus.data?.dims} 维 ·
                        密钥不进入浏览器
                      </p>
                    </div>
                    <span className="kb4-tag">环境配置</span>
                  </div>
                  <p className="kb4-panel-sub">
                    此配置由服务进程环境变量提供，不作为工作区模型档案展示。
                  </p>
                  {canManage ? (
                    <div className="kb4-inline-actions">
                      <button
                        className="btn btn-secondary"
                        type="button"
                        disabled={busy !== null}
                        onClick={() => void rebuildIndex()}
                      >
                        重建索引
                      </button>
                    </div>
                  ) : null}
                </>
              ) : (
                <div className="kb4-source-box">
                  <p>
                    尚未配置向量模型。关键词检索与任务注入仍可使用；新增模型后会先测试连接，再独立建立索引。
                  </p>
                </div>
              )}
            </section>
            <section className="kb4-panel">
              <div className="kb4-panel-head">
                <div>
                  <h2>已保存的模型档案</h2>
                  <p>切换模型会创建独立语料，不与旧向量混用。</p>
                </div>
                <span className="kb4-tag">{profiles.length} 个配置</span>
              </div>
              {models.isPending ? (
                <div className="kb4-skeleton" style={{ height: 90 }} />
              ) : models.isError ? (
                <p className="kb4-panel-sub">
                  模型档案读取失败。
                  <button
                    className="kb4-text-link"
                    type="button"
                    onClick={() => void models.refetch()}
                  >
                    重试
                  </button>
                </p>
              ) : profiles.length === 0 ? (
                <p className="kb4-panel-sub">还没有工作区模型档案。</p>
              ) : (
                <div className="kb4-profile-list">
                  {profiles.map((profile) => (
                    <div className="kb4-profile-row" key={profile.id}>
                      <span className="kb4-provider-mark">
                        {providerMarks[profile.provider]}
                      </span>
                      <div>
                        <h3>
                          {profile.model} · {providerLabels[profile.provider]}
                        </h3>
                        <p>
                          {profile.dims} 维 · 密钥尾号{" "}
                          {profile.api_key_hint || "未配置"} ·{" "}
                          {profile.last_tested_at
                            ? `上次验证 ${formatDateTime(profile.last_tested_at)}`
                            : "尚未验证"}
                        </p>
                        {profile.last_test_error ? (
                          <p className="kb4-field-error">
                            {profile.last_test_error}
                          </p>
                        ) : null}
                      </div>
                      <div className="kb4-profile-actions">
                        {profile.active ? (
                          <span className="kb4-verified">当前使用</span>
                        ) : canManage ? (
                          <>
                            <button
                              className="kb4-mini-button"
                              type="button"
                              disabled={busy !== null}
                              onClick={() => void activateModel(profile)}
                            >
                              {busy === `activate-${profile.id}`
                                ? "提交中…"
                                : "启用并重建"}
                            </button>
                            <button
                              className="kb4-close"
                              type="button"
                              aria-label={`删除 ${profile.model} 配置`}
                              onClick={() => {
                                setError(null);
                                setDeleteProfile(profile);
                              }}
                            >
                              <KnowledgeIcon name="trash" />
                            </button>
                          </>
                        ) : null}
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </section>
            {latestJob ? (
              <ReindexPanel job={latestJob} activeModel={activeModelName} />
            ) : null}
            <section className="kb4-panel">
              <div className="kb4-panel-head">
                <div>
                  <h2>切换模型前，你需要知道</h2>
                  <p>向量维度或模型任一变化，都需要重新计算 embeddings。</p>
                </div>
              </div>
              <div className="kb4-choice-list">
                <div className="kb4-choice">
                  <KnowledgeIcon name="database" />
                  <div>
                    <strong>不同模型的向量不直接比较</strong>
                    <span>
                      新配置使用独立语料，重建完成前继续使用旧模型，避免检索中断。
                    </span>
                  </div>
                </div>
                <div className="kb4-choice">
                  <KnowledgeIcon name="refresh" />
                  <div>
                    <strong>重建只处理已发布知识</strong>
                    <span>
                      当前有 {counts.published} 条已发布知识；{counts.draft}{" "}
                      条草稿和 {counts.archived} 条归档知识不进入索引。
                    </span>
                  </div>
                </div>
              </div>
            </section>
          </div>
          <div className="kb4-settings-stack side">
            <section className="kb4-panel">
              <h2>当前检索链路</h2>
              <div className="kb4-kv" style={{ marginTop: 12 }}>
                <KeyValue label="关键词检索">PostgreSQL</KeyValue>
                <KeyValue label="语义模型">
                  {semanticConfigured
                    ? `${indexStatus.data?.model} · ${indexStatus.data?.dims} 维`
                    : "未配置"}
                </KeyValue>
                <KeyValue label="结果融合">RRF 混合排序</KeyValue>
                <KeyValue label="向量存储">PostgreSQL</KeyValue>
                <KeyValue label="语料隔离">工作区 + 模型 + 维度</KeyValue>
                <KeyValue label="任务消费">预检 + 正式执行</KeyValue>
              </div>
            </section>
            <section className="kb4-panel">
              <h2>索引健康</h2>
              <div className="kb4-kv" style={{ marginTop: 12 }}>
                <KeyValue label="已发布知识">{counts.published} 条</KeyValue>
                <KeyValue label="有效向量分块">
                  {indexStatus.data?.indexed ?? 0}
                </KeyValue>
                <KeyValue label="待处理分块">
                  {indexStatus.data?.pending ?? 0}
                </KeyValue>
                <KeyValue label="失败分块">
                  {indexStatus.data?.failed ?? 0}
                </KeyValue>
                <KeyValue label="上次重建">
                  {latestJob?.finished_at
                    ? formatDateTime(latestJob.finished_at)
                    : "尚无完成记录"}
                </KeyValue>
              </div>
              <p className="kb4-panel-sub">
                编辑已发布知识后，对应条目会重新索引，不需要手动全量重建。
              </p>
            </section>
          </div>
        </div>
      </section>
    );
  }

  function renderConfigure() {
    const tested = modelTest?.signature === modelSignature;
    return (
      <section>
        <button
          className="kb4-back"
          type="button"
          onClick={() => go("settings")}
        >
          <KnowledgeIcon name="back" />
          返回检索与模型
        </button>
        <div className="kb4-settings-head">
          <div>
            <h1 className="kb4-settings-title">新增模型配置</h1>
            <p className="kb4-panel-sub">
              先实际验证连接和模型维度，再保存。启用新模型时需要独立重建索引。
            </p>
          </div>
        </div>
        {error ? (
          <div className="kb4-notice danger" role="alert">
            <KnowledgeIcon name="alert" />
            <div>{error}</div>
          </div>
        ) : null}
        <div className="kb4-settings-grid">
          <section className="kb4-panel">
            <form className="kb4-form" onSubmit={createModel}>
              <div className="kb4-field">
                <span className="kb4-field-label">服务提供方</span>
                <div
                  className="kb4-provider-grid"
                  role="group"
                  aria-label="服务提供方"
                >
                  {(["aliyun", "openai", "custom"] as Provider[]).map(
                    (item) => (
                      <button
                        className="kb4-provider"
                        type="button"
                        key={item}
                        aria-pressed={provider === item}
                        onClick={() => {
                          setProvider(item);
                          setBaseURL(providerDefaults[item]);
                          setModelTest(null);
                        }}
                      >
                        <span className="kb4-provider-mark">
                          {providerMarks[item]}
                        </span>
                        <span>
                          <strong>{providerLabels[item]}</strong>
                          <small>
                            {item === "openai" ? "官方 API" : "OpenAI 兼容"}
                          </small>
                        </span>
                      </button>
                    ),
                  )}
                </div>
              </div>
              <div className="kb4-field">
                <label htmlFor="kb4-api-key">API Key</label>
                <input
                  id="kb4-api-key"
                  type="password"
                  value={apiKey}
                  autoComplete="off"
                  onChange={(event) => {
                    setAPIKey(event.target.value);
                    setModelTest(null);
                  }}
                />
                <small>
                  密钥由服务端加密保存，只回显尾号，不写入任务日志。自定义本地服务可按服务要求留空。
                </small>
              </div>
              <div className="kb4-field">
                <label htmlFor="kb4-base-url">Base URL</label>
                <input
                  id="kb4-base-url"
                  type="url"
                  required
                  value={baseURL}
                  spellCheck={false}
                  placeholder="https://your-embedding-service/v1"
                  onChange={(event) => {
                    setBaseURL(event.target.value);
                    setModelTest(null);
                  }}
                />
              </div>
              <div className="kb4-form-row">
                <div className="kb4-field">
                  <label htmlFor="kb4-model">Embedding 模型</label>
                  <input
                    id="kb4-model"
                    required
                    value={modelName}
                    spellCheck={false}
                    onChange={(event) => {
                      setModelName(event.target.value);
                      setModelTest(null);
                    }}
                  />
                </div>
                <div className="kb4-field">
                  <label htmlFor="kb4-dimensions">向量维度</label>
                  <select
                    id="kb4-dimensions"
                    value={dimensions}
                    onChange={(event) => {
                      setDimensions(Number(event.target.value));
                      setModelTest(null);
                    }}
                  >
                    {[256, 512, 768, 1024, 1536, 3072].map((dims) => (
                      <option value={dims} key={dims}>
                        {dims}
                      </option>
                    ))}
                  </select>
                </div>
              </div>
              <div className="kb4-form-actions">
                <button
                  className="btn btn-secondary"
                  type="button"
                  disabled={
                    busy !== null || !baseURL.trim() || !modelName.trim()
                  }
                  onClick={() => void testModel()}
                >
                  {busy === "test-new-model"
                    ? "正在实际调用…"
                    : "测试连接与维度"}
                </button>
                <button
                  className="btn btn-primary"
                  type="submit"
                  disabled={busy !== null || !tested}
                >
                  {busy === "create-model" ? "保存中…" : "保存并启用"}
                </button>
                {tested ? (
                  <span className="kb4-test-status" role="status">
                    {modelTest.result.model} · {modelTest.result.dims}{" "}
                    维验证通过
                  </span>
                ) : (
                  <span className="kb4-panel-sub">测试通过后才可以保存</span>
                )}
              </div>
              {tested ? (
                <div className="kb4-match">
                  <div className="kb4-match-head">
                    <strong>
                      连接成功，已确认模型返回 {modelTest.result.dims} 维向量
                    </strong>
                    <span className="kb4-verified">
                      <KnowledgeIcon name="check" />
                      可以保存
                    </span>
                  </div>
                  <p className="kb4-panel-sub">
                    保存后会再次验证，并开始为当前工作区的已发布知识建立独立索引。全部分块成功后才启用。
                  </p>
                </div>
              ) : null}
            </form>
          </section>
          <div className="kb4-settings-stack side">
            <section className="kb4-panel">
              <h2>保存后会发生什么</h2>
              <ol className="kb4-flow">
                <li>
                  <strong>验证连接与维度</strong>实际请求 OpenAI 兼容 embeddings
                  接口。
                </li>
                <li>
                  <strong>创建独立向量语料</strong>按工作区、模型和维度隔离。
                </li>
                <li>
                  <strong>重建已发布知识索引</strong>
                  完成前继续使用旧配置，不中断任务。
                </li>
                <li>
                  <strong>全部成功后启用</strong>
                  知识库搜索、预检与执行一起生效。
                </li>
              </ol>
            </section>
            <section className="kb4-panel">
              <h2>密钥与数据边界</h2>
              <ul className="kb4-security-list">
                <li>
                  <KnowledgeIcon name="shield" />
                  <span>
                    <strong>密钥不明文回显</strong>已保存配置只显示尾号。
                  </span>
                </li>
                <li>
                  <KnowledgeIcon name="database" />
                  <span>
                    <strong>按工作区隔离</strong>
                    模型配置、知识正文与向量索引不跨工作区共享。
                  </span>
                </li>
                <li>
                  <KnowledgeIcon name="book" />
                  <span>
                    <strong>只索引已发布知识</strong>
                    发送给模型服务的是知识文本，不包含平台 API Key。
                  </span>
                </li>
              </ul>
            </section>
          </div>
        </div>
      </section>
    );
  }

  return (
    <div className="kb4-page hp-rise">
      {view === "library"
        ? renderLibrary()
        : view === "search"
          ? renderSearch()
          : view === "settings"
            ? renderSettings()
            : renderConfigure()}
      {error && (view === "library" || view === "search") ? (
        <div className="kb4-notice danger" role="alert">
          <KnowledgeIcon name="alert" />
          <div>{error}</div>
        </div>
      ) : null}
      {toast ? (
        <div className="kb4-toast" role="status">
          {toast}
        </div>
      ) : null}

      {selected ? (
        <KnowledgeDrawer
          title={selected.title}
          eyebrow={
            <div>
              <KnowledgeTags entry={selected} />
            </div>
          }
          onClose={() => setSelected(null)}
          footer={
            <>
              {statusOf(selected) === "draft" && canEdit(selected) ? (
                <button
                  className="btn btn-primary"
                  type="button"
                  disabled={busy !== null}
                  onClick={() => void publishEntry(selected)}
                >
                  发布知识
                </button>
              ) : null}
              {canEdit(selected) && !selected.archived_at ? (
                <button
                  className="btn btn-secondary"
                  type="button"
                  onClick={() => openEdit(selected)}
                >
                  <KnowledgeIcon name="edit" />
                  编辑
                </button>
              ) : null}
              {canEdit(selected) && !selected.archived_at ? (
                <button
                  className="btn btn-secondary danger"
                  type="button"
                  onClick={() => {
                    setSelected(null);
                    setError(null);
                    setArchiveFor(selected);
                  }}
                >
                  <KnowledgeIcon name="archive" />
                  归档
                </button>
              ) : null}
            </>
          }
        >
          <section className="kb4-detail-section">
            <h3>知识正文</h3>
            <p className="kb4-detail-body">{selected.body}</p>
          </section>
          <section className="kb4-detail-section">
            <h3>来源与血缘</h3>
            <div className="kb4-source-box">
              {selected.source_issue_id ? (
                <Link href={`/w/${slug}/issues/${selected.source_issue_id}`}>
                  查看来源任务
                </Link>
              ) : (
                <a
                  href={`/w/${slug}/knowledge`}
                  onClick={(event) => {
                    event.preventDefault();
                    setSelected(null);
                  }}
                >
                  手动创建
                </a>
              )}
              <p>
                {selected.source_kind === "run"
                  ? "来自任务运行"
                  : selected.source_kind === "issue"
                    ? "来自任务沉淀"
                    : "手动创建"}{" "}
                · {selected.created_by_name || "系统"} ·{" "}
                {formatDateTime(selected.created_at)}
              </p>
            </div>
          </section>
          <section className="kb4-detail-section">
            <h3>正式运行引用记录</h3>
            {citations.isPending ? (
              <div className="kb4-skeleton" style={{ height: 70 }} />
            ) : citations.isError ? (
              <p className="kb4-panel-sub">
                引用记录读取失败。
                <button
                  className="kb4-text-link"
                  type="button"
                  onClick={() => void citations.refetch()}
                >
                  重试
                </button>
              </p>
            ) : citations.data?.citations.length ? (
              citations.data.citations.map((citation) => (
                <div className="kb4-citation" key={citation.run_id}>
                  <Link href={`/w/${slug}/issues/${citation.issue_id}`}>
                    [{citation.label}] {citation.issue_title}
                  </Link>
                  <span>
                    {citation.cited ? "模型已引用" : "已带入"} ·{" "}
                    {formatDateTime(citation.created_at)}
                  </span>
                </div>
              ))
            ) : (
              <p className="kb4-panel-sub">
                尚无正式运行引用。预检会使用知识，但目前不单独生成引用记录。
              </p>
            )}
          </section>
          <KnowledgeIndexPanel
            entry={selected}
            busy={busy === `index-${selected.id}`}
            onRetry={
              selected.index_status === "failed" && canEdit(selected)
                ? () => void retryIndex(selected)
                : undefined
            }
          />
          <section className="kb4-detail-section">
            <h3>检索与消费</h3>
            <div className="kb4-kv">
              <KeyValue label="发布状态">
                {statusLabel(statusOf(selected))}
              </KeyValue>
              <KeyValue label="任务消费">
                {statusOf(selected) === "published"
                  ? selected.index_status === "failed"
                    ? "正文已发布；索引失败时不进入语义召回"
                    : "允许预检与正式执行检索"
                  : "不进入预检或正式执行"}
              </KeyValue>
              <KeyValue label="本条索引">
                {selected.index_status === "indexed"
                  ? `${selected.index_model} · ${selected.index_dims} 维 · ${selected.embedded_chunks}/${selected.index_chunks} 分块`
                  : selected.index_status === "disabled"
                    ? "语义未启用，关键词可检索"
                    : selected.index_status === "failed"
                      ? "索引失败，正文已保留"
                      : "尚未开放语义检索"}
              </KeyValue>
              <KeyValue label="历史正式引用">
                {selected.citation_count} 次
              </KeyValue>
            </div>
          </section>
        </KnowledgeDrawer>
      ) : null}

      {editor ? (
        <KnowledgeDrawer
          title={editor.entry ? "编辑知识" : "新建知识"}
          eyebrow={<span className="kb4-tag kind">团队知识</span>}
          onClose={() => {
            if (!busy) setEditor(null);
          }}
          footer={
            <>
              <button
                className="btn btn-secondary"
                type="button"
                disabled={
                  busy !== null || !editTitle.trim() || !editBody.trim()
                }
                onClick={() => void saveEntry(false)}
              >
                {busy === "save-entry" ? "保存中…" : "保存草稿"}
              </button>
              <button
                className="btn btn-primary"
                type="button"
                disabled={
                  busy !== null || !editTitle.trim() || !editBody.trim()
                }
                onClick={() => void saveEntry(true)}
              >
                {busy === "save-entry"
                  ? "保存中…"
                  : editor.entry?.published_at
                    ? "保存修改"
                    : "保存并发布"}
              </button>
            </>
          }
        >
          <div className="kb4-form">
            <div className="kb4-field">
              <label htmlFor="kb4-entry-title">标题</label>
              <input
                id="kb4-entry-title"
                required
                maxLength={160}
                value={editTitle}
                placeholder="一句话说清这条知识解决什么问题"
                onChange={(event) => setEditTitle(event.target.value)}
              />
            </div>
            <div className="kb4-field">
              <label htmlFor="kb4-entry-kind">类型</label>
              <select
                id="kb4-entry-kind"
                value={editKind}
                onChange={(event) =>
                  setEditKind(event.target.value as KnowledgeEntry["kind"])
                }
              >
                {Object.entries(kindLabels).map(([kind, label]) => (
                  <option value={kind} key={kind}>
                    {label}
                  </option>
                ))}
              </select>
            </div>
            <div className="kb4-field">
              <label htmlFor="kb4-entry-body">正文</label>
              <textarea
                id="kb4-entry-body"
                required
                maxLength={20000}
                value={editBody}
                placeholder="写清结论、适用条件和证据；不要只贴一段执行日志。"
                onChange={(event) => setEditBody(event.target.value)}
              />
              <small>
                保存草稿不会影响任务；只有已发布内容才进入索引与后续任务上下文。
              </small>
            </div>
            {editor.entry?.source_issue_id ? (
              <div className="kb4-source-box">
                <Link
                  href={`/w/${slug}/issues/${editor.entry.source_issue_id}`}
                >
                  查看来源任务
                </Link>
                <p>来源关系会随知识一起保留。</p>
              </div>
            ) : null}
            {editorError ? <FormError>{editorError}</FormError> : null}
          </div>
        </KnowledgeDrawer>
      ) : null}

      {archiveFor ? (
        <DangerConfirmDialog
          open
          icon="archive"
          title="归档这条知识？"
          description="归档不是删除原文，而是让这条知识退出后续检索和任务注入。"
          targetTitle={archiveFor.title}
          targetMeta={`被引用 ${archiveFor.citation_count} 次 · 更新于 ${formatDateTime(archiveFor.updated_at)}`}
          impacts={[
            "知识会标记为已归档。",
            "后续预检和正式执行不再自动检索或注入。",
          ]}
          retained={[
            "知识原文与归档记录。",
            "历史正式运行中的引用、来源和交接证据。",
          ]}
          alternative={
            <>
              只是内容过时？取消后选择「编辑」，更新内容会重新建立索引并保留引用关系。
            </>
          }
          footnote="历史引用不会受影响"
          confirmLabel="归档知识"
          pending={busy === "archive"}
          error={error}
          onCancel={() => {
            setArchiveFor(null);
            setError(null);
          }}
          onConfirm={() => void archiveEntry(archiveFor)}
        />
      ) : null}

      {deleteProfile ? (
        <DangerConfirmDialog
          open
          icon="delete"
          title="删除这个模型配置？"
          description="只删除未使用的连接配置和密钥，不删除知识正文或历史运行引用。"
          targetTitle={`${deleteProfile.model} · ${providerLabels[deleteProfile.provider]}`}
          targetMeta={`${deleteProfile.dims} 维 · 密钥尾号 ${deleteProfile.api_key_hint || "未配置"}`}
          impacts={[
            "该模型档案与服务端保存的密钥会被删除。",
            "此模型已生成的向量不再作为工作区配置维护。",
          ]}
          retained={["当前启用的模型配置。", "知识正文、来源任务和历史引用。"]}
          alternative={
            <>
              如果只是想换模型，请使用「启用并重建」；全部新分块成功后才切换，不必删除旧配置。
            </>
          }
          confirmLabel="删除模型配置"
          pending={busy === "delete-profile"}
          error={error}
          onCancel={() => {
            setDeleteProfile(null);
            setError(null);
          }}
          onConfirm={() => void removeModel(deleteProfile)}
        />
      ) : null}
    </div>
  );
}
