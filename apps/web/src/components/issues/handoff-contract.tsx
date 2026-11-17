"use client";

import type { components } from "@/lib/api/schema";

type HandoffContract = components["schemas"]["HandoffContract"];
type HandoffArtifact = components["schemas"]["HandoffArtifact"];
type HandoffCheck = components["schemas"]["HandoffCheck"];

const STATUS_STYLE: Record<string, string> = {
  done: "bg-[#e4f1eb] text-[#28765d]",
  partial: "bg-warning-soft text-[#865814]",
  blocked: "bg-[#fbe9e7] text-[#b04a41]",
};

const CHECK_ICON: Record<string, { icon: string; className: string }> = {
  pass: { icon: "✓", className: "bg-[#e4f1eb] text-[#28765d]" },
  fail: { icon: "✗", className: "bg-[#b04a41] text-white" },
  skip: { icon: "–", className: "bg-[#ecf0f2] text-ink-muted" },
};

const AUTHORITY_META: Record<string, { label: string; className: string }> = {
  self: { label: "authority=self", className: "bg-[#ecf0f2] text-ink-muted" },
  daemon: { label: "authority=daemon", className: "bg-[#e4f1eb] text-[#28765d]" },
  reviewer: { label: "authority=reviewer", className: "bg-[#e4f1eb] text-[#28765d]" },
};

function formatSize(size?: number): string {
  if (!size || size <= 0) return "";
  if (size < 1024) return `${size} B`;
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`;
  return `${(size / 1024 / 1024).toFixed(1)} MB`;
}

function ArtifactRow({ artifact }: { artifact: HandoffArtifact }) {
  const verified = artifact.verified ?? false;
  const hashSkipped = verified && artifact.hash_status === "skipped";
  return (
    <div
      className={`flex items-start gap-3 rounded-[10px] px-3 py-2.5 ${
        verified ? "" : "bg-[#fbe9e7]"
      }`}
    >
      <div className="min-w-0 flex-1">
        <p
          className={`font-mono text-[12.5px] font-semibold ${
            verified ? "text-ink" : "text-[#b04a41]"
          }`}
        >
          {artifact.path}
        </p>
        {artifact.description ? (
          <p className="mt-0.5 text-[12.5px] leading-[1.6] text-ink-muted">
            {artifact.description}
          </p>
        ) : null}
        {verified && artifact.sha256 ? (
          <p className="mt-0.5 font-mono text-[11px] text-ink-muted">
            sha256 {artifact.sha256.slice(0, 12)}…
            {artifact.size ? ` · ${formatSize(artifact.size)}` : ""}
          </p>
        ) : null}
        {hashSkipped ? (
          <p className="mt-0.5 font-mono text-[11px] text-ink-muted">
            {formatSize(artifact.size)} · 跳过哈希（&gt;256MB，完整性未验证）
          </p>
        ) : null}
      </div>
      {artifact.kind ? (
        <span className="shrink-0 rounded-full bg-[#ecf0f2] px-2 py-0.5 text-[11px] text-ink-muted">
          {artifact.kind}
        </span>
      ) : null}
      <span
        className={`shrink-0 text-[12px] font-semibold ${
          verified ? "text-[#28765d]" : "text-[#b04a41]"
        }`}
      >
        {verified ? "✓ 存在" : "✗ 缺失"}
      </span>
    </div>
  );
}

function CheckRow({ check }: { check: HandoffCheck }) {
  const meta = CHECK_ICON[check.status ?? "skip"] ?? CHECK_ICON.skip;
  const authority = AUTHORITY_META[check.authority ?? "self"] ?? AUTHORITY_META.self;
  const isSelf = (check.authority ?? "self") === "self";
  return (
    <div
      className={`flex items-center gap-3 rounded-[10px] border px-3 py-2.5 ${
        check.status === "fail"
          ? "border-[#b04a41] bg-[#fbe9e7]"
          : "border-[#ecf0f2]"
      }`}
    >
      <span
        className={`grid h-[22px] w-[22px] shrink-0 place-items-center rounded-full text-[12px] font-bold ${meta.className}`}
      >
        {meta.icon}
      </span>
      <div className="min-w-0 flex-1">
        <p className="text-[13px] font-semibold text-ink">
          {check.name}
          <span
            className={`ml-2 rounded-full px-2 py-0.5 align-middle text-[10.5px] font-medium ${authority.className}`}
          >
            {authority.label}
          </span>
        </p>
        {check.evidence ? (
          <p className="font-mono text-[11.5px] text-ink-muted">
            {check.evidence}
            {isSelf ? "（模型自报，未经平台复跑）" : ""}
          </p>
        ) : null}
      </div>
    </div>
  );
}

export function HandoffContractPanel({ contract }: { contract: HandoffContract }) {
  const status = contract.status ?? "done";
  const effective = contract.effective_status || status;
  const effectiveOverrode = effective !== status;
  const artifacts = contract.artifacts ?? [];
  const checks = contract.checks ?? [];
  const verifiedCount = artifacts.filter((artifact) => artifact.verified).length;
  const missingCount = artifacts.length - verifiedCount;
  const review = contract.review;

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-2">
        <span
          className={`rounded-full px-3 py-1 text-[11.5px] font-semibold ${
            STATUS_STYLE[status] ?? STATUS_STYLE.done
          }`}
        >
          自报 {status}
        </span>
        <span
          className={`rounded-full px-3 py-1 text-[11.5px] font-semibold ${
            effectiveOverrode
              ? "bg-warning-soft text-[#865814]"
              : (STATUS_STYLE[effective] ?? STATUS_STYLE.done)
          }`}
        >
          机器结论 {effective}
          {effectiveOverrode && missingCount > 0
            ? ` · ${missingCount} 项交付物缺失`
            : ""}
        </span>
        {artifacts.length > 0 ? (
          <span
            className={`rounded-full px-3 py-1 text-[11.5px] font-semibold ${
              verifiedCount === artifacts.length
                ? "bg-[#ecf0f2] text-ink-muted"
                : "bg-[#fbe9e7] text-[#b04a41]"
            }`}
          >
            机器校验 {verifiedCount}/{artifacts.length}
          </span>
        ) : null}
        <span className="rounded-full bg-[#ecf0f2] px-3 py-1 text-[11.5px] text-ink-muted">
          handoff/2
        </span>
        {contract.confidence ? (
          <span className="rounded-full bg-[#ecf0f2] px-3 py-1 text-[11.5px] text-ink-muted">
            置信度 {contract.confidence}
          </span>
        ) : null}
      </div>

      {status === "blocked" && contract.blocked_by ? (
        <div className="rounded-[10px] bg-[#fbe9e7] px-3.5 py-3 text-sm leading-relaxed">
          <p className="text-[12px] font-semibold text-[#b04a41]">卡在哪</p>
          <p className="mt-1">{contract.blocked_by}</p>
        </div>
      ) : null}

      {artifacts.length > 0 ? (
        <div>
          <p className="text-[13px] font-semibold text-[#61747b]">
            交付物清单
            <span className="ml-2 font-normal text-ink-muted">
              daemon 实测存在性与 sha256，缺失会被标红
            </span>
          </p>
          <div className="mt-1.5 space-y-1.5">
            {artifacts.map((artifact) => (
              <ArtifactRow key={artifact.path} artifact={artifact} />
            ))}
          </div>
        </div>
      ) : null}

      {checks.length > 0 ? (
        <div>
          <p className="text-[13px] font-semibold text-[#61747b]">
            自动检查
            <span className="ml-2 font-normal text-ink-muted">
              authority=self 是模型自报，平台不背书
            </span>
          </p>
          <div className="mt-1.5 space-y-1.5">
            {checks.map((check) => (
              <CheckRow key={check.name} check={check} />
            ))}
          </div>
        </div>
      ) : null}

      {review ? (
        <div>
          <p className="text-[13px] font-semibold text-[#61747b]">
            人工验收
            <span className="ml-2 font-normal text-ink-muted">
              审核动作写入契约，形成血缘
            </span>
          </p>
          <div className="mt-1.5 flex items-start gap-3 rounded-[10px] border border-[#ecf0f2] px-3 py-2.5">
            <span
              className={`grid h-[26px] w-[26px] shrink-0 place-items-center rounded-full text-[11px] font-bold ${
                review.decision === "approved"
                  ? "bg-[#e4f1eb] text-[#28765d]"
                  : "bg-[#fbe9e7] text-[#b04a41]"
              }`}
            >
              {(review.reviewer ?? "审").slice(0, 1).toUpperCase()}
            </span>
            <div className="min-w-0 flex-1 text-[13px] leading-[1.6]">
              <p>
                <strong>{review.reviewer || "审核人"}</strong>{" "}
                {review.decision === "approved" ? "通过了这一棒" : "退回了这一棒"}
                {review.decided_at ? (
                  <span className="ml-1 text-[12px] text-ink-muted">
                    · {new Date(review.decided_at).toLocaleString("zh-CN")}
                  </span>
                ) : null}
              </p>
              {review.note ? (
                <p className="mt-1 rounded-[7px] bg-[#ecf0f2] px-2.5 py-1.5 text-[12.5px] text-ink-muted">
                  {review.note}
                </p>
              ) : null}
            </div>
          </div>
        </div>
      ) : null}
    </div>
  );
}
