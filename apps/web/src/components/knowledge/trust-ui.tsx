"use client";

import type { ReactNode } from "react";
import type { KnowledgeEntry, KnowledgeResponse } from "@/lib/api/types";
import "./trust-ui.css";

type Retrieval = NonNullable<KnowledgeResponse["retrieval"]>;
type Candidate = Retrieval["candidates"][number];

const sourceLabels: Record<string, string> = {
  search: "手动搜索",
  issue_title: "任务标题",
  issue_description: "任务描述",
  turn_brief: "当前棒 brief",
  previous_summary: "上一棒摘要",
};

const reasonLabels: Record<string, string> = {
  passed_relevance: "通过相关性检查",
  passed_relevance_and_budget: "通过相关性与预算检查",
  result_limit: "相关，但超出本次结果数量",
  character_budget: "相关，但上下文预算不足",
  single_character_collision: "低于语义门槛，只有单字碰撞",
  below_semantic_threshold: "低于语义相似度门槛",
  insufficient_keyword_evidence: "有效关键词证据不足",
};

const fallbackLabels: Record<string, string> = {
  embedding_not_configured: "未配置向量模型，本次使用关键词检索。",
  embedding_configuration_unavailable:
    "向量模型配置暂不可用，本次使用关键词检索。",
  embedding_query_failed:
    "向量查询失败，本次仅使用已成功索引的知识做关键词降级检索。",
  retrieval_storage_failed: "检索存储暂不可用，本次没有注入知识。",
  knowledge_disabled: "这个任务已关闭知识注入；保留查询来源供复查。",
  empty_query: "没有可用于检索的文本。",
};

export function TrustIcon({
  name,
}: {
  name: "check" | "alert" | "filter" | "shield" | "book";
}) {
  const paths: Record<typeof name, ReactNode> = {
    check: <path d="m5 12 4 4L19 6" />,
    alert: (
      <path d="M12 8v5M12 17h.01M10.3 3.7 2.6 17a2 2 0 0 0 1.7 3h15.4a2 2 0 0 0 1.7-3L13.7 3.7a2 2 0 0 0-3.4 0Z" />
    ),
    filter: <path d="M4 5h16l-6 7v6l-4 2v-8L4 5Z" />,
    shield: (
      <>
        <path d="M12 3 4 6v6c0 5 3.5 8 8 9 4.5-1 8-4 8-9V6l-8-3Z" />
        <path d="m8.5 12 2.2 2.2 4.8-5" />
      </>
    ),
    book: (
      <>
        <path d="M4 19.5v-15A2.5 2.5 0 0 1 6.5 2H20v20H6.5a2.5 2.5 0 0 1-2.5-2.5Z" />
        <path d="M8 7h8M8 11h8M8 15h5" />
      </>
    ),
  };
  return (
    <svg className="hp-trust-icon" viewBox="0 0 24 24" aria-hidden="true">
      {paths[name]}
    </svg>
  );
}

export function KnowledgeIndexBadge({ entry }: { entry: KnowledgeEntry }) {
  let label = "未进入索引";
  let className = "";
  if (entry.archived_at) label = "索引已移除";
  else if (entry.index_status === "indexed") {
    label = `索引可用 · ${entry.embedded_chunks}/${entry.index_chunks} 分块`;
    className = " indexed";
  } else if (entry.index_status === "failed") {
    label = "索引失败 · 正文已保留";
    className = " failed";
  } else if (
    entry.index_status === "indexing" ||
    entry.index_status === "pending"
  ) {
    label = entry.index_status === "indexing" ? "正在建立索引" : "等待索引";
  } else if (entry.published_at) label = "语义未启用 · 关键词可检索";
  return <span className={`kb5-soft-status${className}`}>{label}</span>;
}

export function KnowledgeIndexPanel({
  entry,
  onRetry,
  busy = false,
}: {
  entry: KnowledgeEntry;
  onRetry?: () => void;
  busy?: boolean;
}) {
  const published = Boolean(entry.published_at) && !entry.archived_at;
  const indexed = entry.index_status === "indexed";
  const failed = entry.index_status === "failed";
  const working =
    entry.index_status === "pending" || entry.index_status === "indexing";
  const state = (done: boolean, active: boolean) =>
    done ? "完成" : failed ? "未完成" : active ? "进行中" : "待执行";
  return (
    <section className="kb5-index-preview" aria-label="发布与索引状态">
      <div className="kb5-index-title">
        <h3>正文与索引是两件事</h3>
        <span
          className={`kb4-tag${indexed ? " published" : failed ? " archived" : " draft"}`}
        >
          {indexed
            ? "检索已开放"
            : failed
              ? "索引失败"
              : published
                ? "正文已发布"
                : "草稿"}
        </span>
      </div>
      <p>
        {failed
          ? "发布版本和正文都已保存。只需重试索引，不需要重新粘贴内容。"
          : indexed
            ? `${entry.index_model} · 实测 ${entry.index_dims} 维 · ${entry.embedded_chunks}/${entry.index_chunks} 个分块可检索。`
            : entry.index_status === "disabled" && published
              ? "当前未配置向量模型；正文可检索关键词，配置模型后再建立语义索引。"
              : "发布后依次保存版本、生成正文分块、调用向量模型并校验实际维度。"}
      </p>
      <ol className="kb5-publish-steps">
        <li>
          <span className="kb5-step-mark">
            <TrustIcon name="check" />
          </span>
          <div>
            <strong>保存发布版本</strong>
            <p>标题、正文和来源保留</p>
          </div>
          <span className="kb5-step-state">
            {published ? "完成" : "待发布"}
          </span>
        </li>
        <li>
          <span className="kb5-step-mark">
            <TrustIcon name="book" />
          </span>
          <div>
            <strong>生成正文分块</strong>
            <p>
              {entry.index_chunks > 0
                ? `${entry.index_chunks} 个分块`
                : "按正文长度分块"}
            </p>
          </div>
          <span className="kb5-step-state">
            {state(entry.index_chunks > 0, published)}
          </span>
        </li>
        <li>
          <span className="kb5-step-mark">
            <TrustIcon name="book" />
          </span>
          <div>
            <strong>调用向量模型</strong>
            <p>{entry.index_model || "使用当前工作区模型"}</p>
          </div>
          <span className="kb5-step-state">
            {state(entry.embedded_chunks > 0, working)}
          </span>
        </li>
        <li>
          <span className="kb5-step-mark">
            <TrustIcon name="shield" />
          </span>
          <div>
            <strong>校验并开放检索</strong>
            <p>
              {entry.index_dims > 0
                ? `接口返回 ${entry.index_dims} 维`
                : "以接口实际维度为准"}
            </p>
          </div>
          <span className="kb5-step-state">
            {indexed ? "完成" : failed ? "失败" : "待执行"}
          </span>
        </li>
      </ol>
      {failed ? (
        <div className="kb5-index-error" role="alert">
          <TrustIcon name="alert" />
          <div>
            <strong>正文没有丢，检索尚未开放。</strong>
            <p>{entry.index_error || "向量服务暂时不可用。"}</p>
            {onRetry ? (
              <button
                className="btn btn-primary"
                type="button"
                disabled={busy}
                onClick={onRetry}
              >
                {busy ? "正在重试…" : "重试生成向量"}
              </button>
            ) : null}
          </div>
        </div>
      ) : null}
    </section>
  );
}

function Score({ value }: { value: number | null }) {
  return <>{value === null ? "—" : value.toFixed(3)}</>;
}

function CandidateCard({
  candidate,
  threshold,
  onOpenEntry,
}: {
  candidate: Candidate;
  threshold: number;
  onOpenEntry?: (id: string) => void;
}) {
  return (
    <article className="kb5-result-card">
      <div className="kb5-result-top">
        <div>
          <span className="kb5-decision">
            <TrustIcon name="check" />
            {candidate.decision === "injected" ? "已带入任务" : "通过质量检查"}
          </span>
        </div>
        <span className="kb5-rank">RRF 第 {candidate.rank} 名</span>
      </div>
      {onOpenEntry ? (
        <button
          className="kb5-result-title"
          type="button"
          onClick={() => onOpenEntry(candidate.entry_id)}
        >
          {candidate.title}
        </button>
      ) : (
        <h2>{candidate.title}</h2>
      )}
      <p className="kb5-result-copy">{candidate.content}</p>
      <div className="kb5-score-grid">
        <div>
          <span>语义相似度</span>
          <strong>
            <Score value={candidate.semantic_score} />
          </strong>
          <small>
            {candidate.semantic_score === null
              ? "本次未走语义召回"
              : `门槛 ${threshold}`}
          </small>
        </div>
        <div>
          <span>关键词质量</span>
          <strong>{candidate.keyword_quality} 个有效词元</strong>
          <small>
            {candidate.matched_terms.length
              ? candidate.matched_terms.join(" / ")
              : "无有效词元命中"}
          </small>
        </div>
        <div>
          <span>RRF 排序分</span>
          <strong>{candidate.rrf_score.toFixed(4)}</strong>
          <small>只用于排序，不是语义相似度</small>
        </div>
      </div>
      <div className="kb5-result-foot">
        <span>实际输入：知识标题 + 分块正文</span>
        <span>{reasonLabels[candidate.reason] ?? candidate.reason}</span>
      </div>
    </article>
  );
}

export function RetrievalTrace({
  retrieval,
  onOpenEntry,
  compact = false,
}: {
  retrieval: Retrieval;
  onOpenEntry?: (id: string) => void;
  compact?: boolean;
}) {
  const selected = retrieval.candidates.filter(
    (item) => item.decision === "selected" || item.decision === "injected",
  );
  const filtered = retrieval.candidates.filter(
    (item) => item.decision === "filtered",
  );
  const semanticCount = retrieval.candidates.filter(
    (item) => item.semantic_score !== null,
  ).length;
  const keywordPassed = retrieval.candidates.filter(
    (item) => item.exact_match || item.keyword_quality >= 2,
  ).length;
  return (
    <div className={`kb5-retrieval${compact ? " compact" : ""}`}>
      <section
        className="kb5-query-panel"
        aria-labelledby="retrieval-input-title"
      >
        <div className="kb5-section-head">
          <div>
            <h2 id="retrieval-input-title">这次检索实际使用了什么</h2>
            <p>
              查询来源、候选分数和过滤决定均来自本次 API
              记录；文档向量只使用知识标题与分块正文。
            </p>
          </div>
          <span className="kb5-mode-badge">{retrieval.effective_mode}</span>
        </div>
        <div className="kb5-query-sources">
          {retrieval.sources.map((source) => (
            <div key={source.source}>
              <span>
                {sourceLabels[source.source] ?? source.source}
                {source.included ? <b>已纳入</b> : null}
              </span>
              <strong>
                {source.included
                  ? source.text
                  : `未纳入 · ${source.reason || "无内容"}`}
              </strong>
            </div>
          ))}
        </div>
        <div className="kb5-vector-input">
          <span>
            发送给 {retrieval.model || "关键词检索器"} 的查询文本
            {retrieval.dims ? ` · ${retrieval.dims} 维` : ""}
          </span>
          <code>{retrieval.query || "（空查询）"}</code>
        </div>
        {retrieval.fallback_reason ? (
          <p className="kb5-fallback">
            <TrustIcon name="alert" />
            {fallbackLabels[retrieval.fallback_reason] ??
              retrieval.fallback_reason}
          </p>
        ) : null}
      </section>
      <ol className="kb5-retrieval-pipeline" aria-label="检索处理流程">
        <li>
          <span>语义候选</span>
          <strong>{semanticCount} 条</strong>
          <small>门槛 {retrieval.threshold}</small>
        </li>
        <li>
          <span>关键词质量</span>
          <strong>{keywordPassed} 条有直接证据</strong>
          <small>单字碰撞不算有效命中</small>
        </li>
        <li>
          <span>RRF 融合</span>
          <strong>{retrieval.candidates.length} 条候选已排序</strong>
          <small>排序分与相似度分开</small>
        </li>
        <li>
          <span>
            {retrieval.candidates.some((item) => item.decision === "injected")
              ? "按预算注入"
              : "返回结果"}
          </span>
          <strong>
            {retrieval.selected_count} 条 · 过滤 {retrieval.filtered_count} 条
          </strong>
          <small>结果上限 {retrieval.result_limit}</small>
        </li>
      </ol>
      <div className="kb5-results-layout">
        <div>
          <div className="kb4-list-heading">
            <strong>
              {retrieval.candidates.some((item) => item.decision === "injected")
                ? `实际带入本棒 · ${selected.length} 条`
                : `本次命中 · ${selected.length} 条`}
            </strong>
            <span>相关度门槛 {retrieval.threshold}</span>
          </div>
          {selected.length ? (
            selected.map((candidate) => (
              <CandidateCard
                key={candidate.entry_id}
                candidate={candidate}
                threshold={retrieval.threshold}
                onOpenEntry={onOpenEntry}
              />
            ))
          ) : (
            <div className="kb5-no-results">
              <TrustIcon name="filter" />
              <strong>没有内容通过相关性检查</strong>
              <p>弱相关候选不会被静默塞给智能体。</p>
            </div>
          )}
          {filtered.length ? (
            <details className="kb5-filtered">
              <summary>
                <span>
                  <TrustIcon name="filter" />
                  已过滤 {filtered.length} 条 · 不进入任务上下文
                </span>
                <span>查看过滤原因</span>
              </summary>
              {filtered.map((candidate) => (
                <div className="kb5-filtered-body" key={candidate.entry_id}>
                  <div>
                    <h3>{candidate.title}</h3>
                    <p>{candidate.content}</p>
                  </div>
                  <dl>
                    <div>
                      <dt>语义相似度</dt>
                      <dd>
                        <Score value={candidate.semantic_score} />
                      </dd>
                    </div>
                    <div>
                      <dt>关键词碰撞</dt>
                      <dd>
                        {candidate.collision_terms.length
                          ? candidate.collision_terms.join(" / ")
                          : "无"}
                      </dd>
                    </div>
                    <div>
                      <dt>平台决定</dt>
                      <dd>
                        <strong>
                          {reasonLabels[candidate.reason] ?? candidate.reason}
                        </strong>
                      </dd>
                    </div>
                  </dl>
                </div>
              ))}
              <p className="kb5-filtered-note">
                过滤记录保留在本次检索轨迹中，可复查；不是让候选知识悄悄消失。
              </p>
            </details>
          ) : null}
        </div>
        <aside className="kb5-search-aside">
          <section>
            <h2>分数各自回答什么</h2>
            <dl className="kb5-definition-list">
              <div>
                <dt>语义相似度</dt>
                <dd>查询与知识内容是否谈同一件事。</dd>
              </div>
              <div>
                <dt>关键词质量</dt>
                <dd>是否有足够有意义的字面证据。</dd>
              </div>
              <div>
                <dt>RRF 排序分</dt>
                <dd>多路候选如何排先后，不能当相似度展示。</dd>
              </div>
            </dl>
          </section>
          <section>
            <h2>可信度边界</h2>
            <p className="kb5-aside-note">
              平台只能证明“已检索”或“已带入”。模型是否真的使用，还要在任务交接中核对摘要提及与原始
              citations。
            </p>
          </section>
        </aside>
      </div>
    </div>
  );
}
