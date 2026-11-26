"use client";

import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type {
  Citation,
  CitationsResponse,
  KnowledgeResponse,
} from "@/lib/api/types";
import { TrustIcon } from "./trust-ui";

type Candidate = NonNullable<
  KnowledgeResponse["retrieval"]
>["candidates"][number];

export function CitationReviewCard({
  slug,
  runID,
  citation,
  structuredCitations,
  candidate,
  canReview,
  onReviewed,
}: {
  slug: string;
  runID: string;
  citation: Citation;
  structuredCitations: string[];
  candidate?: Candidate;
  canReview: boolean;
  onReviewed: (response: CitationsResponse) => void;
}) {
  const [reviewing, setReviewing] = useState(false);
  const [confirmed, setConfirmed] = useState(false);
  const [busy, setBusy] = useState<"aligned" | "context_only" | null>(null);
  const [error, setError] = useState<string | null>(null);
  const aligned = citation.review_state === "aligned";
  const contextOnly = citation.review_state === "context_only";
  const declaration = JSON.stringify(structuredCitations);

  async function review(decision: "aligned" | "context_only") {
    setBusy(decision);
    setError(null);
    try {
      const response = await apiFetch<CitationsResponse>(
        `/api/workspaces/${encodeURIComponent(slug)}/runs/${encodeURIComponent(runID)}/citations/${encodeURIComponent(citation.entry_id)}/review`,
        {
          method: "PUT",
          body: {
            decision,
            confirmed: decision === "aligned" ? confirmed : false,
          },
        },
      );
      onReviewed(response);
      setReviewing(false);
      setConfirmed(false);
    } catch (err) {
      setError(
        err instanceof ApiError ? err.message : "引用核验保存失败，请重试。",
      );
    } finally {
      setBusy(null);
    }
  }

  return (
    <section
      className={`ik5-citation-audit${aligned ? " is-aligned" : contextOnly ? " is-context-only" : ""}`}
      aria-labelledby={`citation-${citation.entry_id}`}
    >
      <div className="ik5-audit-head">
        <span className="ik5-audit-icon">
          <TrustIcon
            name={aligned ? "check" : contextOnly ? "book" : "alert"}
          />
        </span>
        <div>
          <h3 id={`citation-${citation.entry_id}`}>
            {aligned
              ? `${citation.label} 引用已由人工核验`
              : contextOnly
                ? `${citation.label} 仅带入，未登记为引用`
                : "引用登记待核验"}
          </h3>
          <p>
            {aligned
              ? "人工确认了摘要编号与知识原文的指向；模型原始摘要和 citations 均未被改写。"
              : contextOnly
                ? "保留平台注入记录，不把这个编号计为正式引用。"
                : `摘要出现 [${citation.label}] ${citation.mention_count} 次，但结构化 citations 没有登记它。平台带入过，不等于模型已经正确登记引用。`}
          </p>
        </div>
        {!aligned && !contextOnly ? (
          <span className="ik5-audit-badge">1 处不一致</span>
        ) : null}
      </div>

      {!contextOnly ? (
        <div className="ik5-citation-facts">
          <div>
            <span>平台已带入</span>
            <strong>
              <b>{citation.label}</b>
              {citation.title}
            </strong>
            <small className="positive">
              <TrustIcon name="check" />
              有注入记录
            </small>
          </div>
          <div>
            <span>摘要中出现</span>
            <strong>
              <b>[{citation.label}]</b>共 {citation.mention_count} 处
            </strong>
            <small className={aligned ? "positive" : "warning"}>
              <TrustIcon name={aligned ? "check" : "alert"} />
              {aligned ? "指向已确认" : "检测到文本提及"}
            </small>
          </div>
          <div>
            <span>模型原始结构化声明</span>
            <strong>
              <code>citations = {declaration}</code>
            </strong>
            <small>
              <TrustIcon name="book" />
              {citation.cited ? "模型已登记" : "模型未登记；人工核验不会改写"}
            </small>
          </div>
        </div>
      ) : (
        <div className="ik5-context-only">
          <span className="ik5-memory-tag">{citation.label}</span>
          <div>
            <strong>{citation.title}</strong>
            <p>
              仅作为上下文带入，不计为正式引用。保留摘要原文和模型原始声明，方便以后复查。
            </p>
            <code>
              citations = {declaration} · cited = false · injected = true
            </code>
          </div>
        </div>
      )}

      {aligned ? (
        <div className="ik5-aligned-note">
          <TrustIcon name="shield" />
          <p>
            <strong>{citation.label} 已登记为正式引用。</strong>
            {citation.reviewed_by_name || "任务审核人"} 核对摘要与原文后确认
            {citation.reviewed_at
              ? ` · ${new Date(citation.reviewed_at).toLocaleString("zh-CN")}`
              : ""}
            。
          </p>
        </div>
      ) : null}

      {!aligned && canReview ? (
        <div className="ik5-audit-actions">
          <p>
            {contextOnly
              ? "如果这里的编号确实指向这条知识，可以重新核验。"
              : "请确认摘要里的编号是否确实指向这条知识。不要仅凭编号自动补写。"}
          </p>
          <button
            className="btn btn-primary"
            type="button"
            disabled={busy !== null}
            onClick={() => {
              setReviewing((value) => !value);
              setError(null);
            }}
          >
            {reviewing
              ? "收起核验"
              : contextOnly
                ? "重新核验"
                : "核验并登记引用"}
          </button>
          {!contextOnly ? (
            <button
              className="btn btn-secondary"
              type="button"
              disabled={busy !== null}
              onClick={() => void review("context_only")}
            >
              {busy === "context_only" ? "正在保存…" : "保留为仅带入"}
            </button>
          ) : null}
        </div>
      ) : null}

      {reviewing && canReview ? (
        <div className="ik5-review-box">
          <div className="ik5-review-heading">
            <h4>核对 [{citation.label}] 指向的知识</h4>
            <p>一侧是模型摘要中的原话，另一侧是平台实际带入的知识分块。</p>
          </div>
          <div className="ik5-review-evidence">
            <div>
              {citation.mention_excerpts.length ? (
                citation.mention_excerpts.map((excerpt, index) => (
                  <blockquote key={`${index}-${excerpt}`}>
                    “{excerpt}”<cite>交付摘要 · 提及 {index + 1}</cite>
                  </blockquote>
                ))
              ) : (
                <blockquote>没有可用的摘要摘录。</blockquote>
              )}
            </div>
            <article>
              <span className="ik5-memory-tag">{citation.label}</span>
              <h4>{citation.title}</h4>
              <p>
                {candidate?.content ||
                  "该运行保留了带入记录，但没有可展示的分块正文。"}
              </p>
              <small>
                chunk {citation.chunk_id || "未记录"} · 平台实际带入内容
              </small>
            </article>
          </div>
          <label className="ik5-review-confirm">
            <input
              type="checkbox"
              checked={confirmed}
              onChange={(event) => setConfirmed(event.target.checked)}
            />
            <span>
              <strong>确认摘要中的 [{citation.label}] 指向上述知识</strong>
              <small>
                登记只保存人工决定，不修改模型原始摘要或 citations。
              </small>
            </span>
          </label>
          <div className="ik5-review-actions">
            <button
              className="btn btn-primary"
              type="button"
              disabled={!confirmed || busy !== null}
              onClick={() => void review("aligned")}
            >
              {busy === "aligned" ? "正在登记…" : `登记 ${citation.label} 引用`}
            </button>
            <button
              className="btn btn-secondary"
              type="button"
              disabled={busy !== null}
              onClick={() => setReviewing(false)}
            >
              取消核验
            </button>
          </div>
        </div>
      ) : null}
      {error ? (
        <p className="ik5-review-error" role="alert">
          {error}
        </p>
      ) : null}
      <p className="ik5-audit-footnote">
        正常交接若 citations
        与摘要一致，不增加这一步；只有“正文提及但声明缺失”或已有人工作出决定时才显示这张卡。
      </p>
    </section>
  );
}
