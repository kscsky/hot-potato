"use client";

import type { components } from "@/lib/api/schema";

type HandoffContract = components["schemas"]["HandoffContract"];
type HandoffArtifact = components["schemas"]["HandoffArtifact"];
type HandoffCheck = components["schemas"]["HandoffCheck"];

const STATUS_META: Record<string, { label: string; className: string }> = {
  done: { label: "done · 自报完成", className: "bg-[#e4f1eb] text-[#28765d]" },
  partial: { label: "partial · 部分完成", className: "bg-warning-soft text-[#865814]" },
  blocked: { label: "blocked · 卡住", className: "bg-[#fbe9e7] text-[#b04a41]" },
};

const CHECK_ICON: Record<string, { icon: string; className: string }> = {
  pass: { icon: "✓", className: "bg-[#e4f1eb] text-[#28765d]" },
  fail: { icon: "✗", className: "bg-[#b04a41] text-white" },
  skip: { icon: "–", className: "bg-[#ecf0f2] text-ink-muted" },
};

function formatSize(size?: number): string {
  if (!size || size <= 0) return "";
  if (size < 1024) return `${size} B`;
  if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KB`;
  return `${(size / 1024 / 1024).toFixed(1)} MB`;
}

function ArtifactRow({ artifact }: { artifact: HandoffArtifact }) {
  const verified = artifact.verified ?? false;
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
        <p className="text-[13px] font-semibold text-ink">{check.name}</p>
        {check.evidence ? (
          <p className="font-mono text-[11.5px] text-ink-muted">{check.evidence}</p>
        ) : null}
      </div>
    </div>
  );
}

export function HandoffContractPanel({ contract }: { contract: HandoffContract }) {
  const status = contract.status ?? "done";
  const statusMeta = STATUS_META[status] ?? STATUS_META.done;
  const artifacts = contract.artifacts ?? [];
  const checks = contract.checks ?? [];
  const verifiedCount = artifacts.filter((artifact) => artifact.verified).length;

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-2">
        <span
          className={`rounded-full px-3 py-1 text-[11.5px] font-semibold ${statusMeta.className}`}
        >
          {statusMeta.label}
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
          <p className="text-[13px] font-semibold text-[#61747b]">自动检查</p>
          <div className="mt-1.5 space-y-1.5">
            {checks.map((check) => (
              <CheckRow key={check.name} check={check} />
            ))}
          </div>
        </div>
      ) : null}
    </div>
  );
}
