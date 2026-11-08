"use client";

import Link from "next/link";
import { useState, type ReactNode } from "react";
import { ApiError } from "@/lib/api/client";
import { buttonPrimaryClass, buttonSecondaryClass } from "./form";

export function PageHeader({
  title,
  subtitle,
  actions,
  backHref,
  backLabel,
}: {
  title: string;
  subtitle?: string;
  actions?: ReactNode;
  backHref?: string;
  backLabel?: string;
}) {
  return (
    <div className="flex flex-wrap items-end justify-between gap-7">
      <div>
        {backHref ? (
          <Link
            href={backHref}
            className="mb-3 inline-flex text-[13px] font-semibold text-ink-muted hover:text-ink"
          >
            ← {backLabel ?? "返回"}
          </Link>
        ) : null}
        <h1 className="max-w-[900px] overflow-hidden font-display text-[clamp(36px,4vw,52px)] font-medium leading-[1.08] tracking-[-0.045em]">
          <span className="hp-title-reveal">{title}</span>
        </h1>
        {subtitle ? (
          <p className="mt-3.5 max-w-[700px] text-base leading-[1.65] text-ink-muted">
            {subtitle}
          </p>
        ) : null}
      </div>
      {actions ? (
        <div className="flex flex-wrap items-center gap-2.5">{actions}</div>
      ) : null}
    </div>
  );
}

export function Card({
  children,
  className = "",
}: {
  children: ReactNode;
  className?: string;
}) {
  return (
    <section className={`rounded-[18px] bg-paper-raised p-5 ${className}`}>
      {children}
    </section>
  );
}

export function CardHead({
  title,
  meta,
  actions,
}: {
  title: string;
  meta?: string;
  actions?: ReactNode;
}) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-3">
      <h2 className="text-base font-semibold">{title}</h2>
      <div className="flex items-center gap-2">
        {meta ? (
          <span className="text-[11px] font-semibold uppercase tracking-[0.14em] text-ink-muted">
            {meta}
          </span>
        ) : null}
        {actions}
      </div>
    </div>
  );
}

type Tone = "muted" | "ok" | "warn" | "danger" | "info" | "butter";

const pillTones: Record<Tone, string> = {
  muted: "bg-paper-deep text-ink-muted",
  ok: "bg-success-soft text-leaf",
  warn: "bg-warning-soft text-warning-ink",
  danger: "bg-danger-soft text-danger",
  info: "bg-teal-soft text-ember-strong",
  butter: "bg-warning-soft text-warning-ink",
};

export function Pill({
  children,
  tone = "muted",
  className = "",
}: {
  children: ReactNode;
  tone?: Tone;
  className?: string;
}) {
  return (
    <span
      className={`inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-[11px] font-semibold ${pillTones[tone]} ${className}`}
    >
      {children}
    </span>
  );
}

export function Dot({ tone = "muted" }: { tone?: Tone }) {
  const colors: Record<Tone, string> = {
    muted: "bg-ink-muted/40",
    ok: "bg-leaf",
    warn: "bg-butter",
    danger: "bg-danger",
    info: "bg-ember",
    butter: "bg-butter",
  };
  return (
    <span
      aria-hidden="true"
      className={`h-1.5 w-1.5 rounded-full ${colors[tone]}`}
    />
  );
}

export function LoadingBlock({
  rows = 3,
  label,
}: {
  rows?: number;
  label?: string;
}) {
  return (
    <div aria-busy="true" className="mt-6 space-y-3">
      {label ? <p className="text-sm text-ink-muted">{label}</p> : null}
      {Array.from({ length: rows }).map((_, index) => (
        <div
          key={index}
          className="h-20 animate-pulse rounded-[16px] bg-paper-raised"
        />
      ))}
    </div>
  );
}

export function ErrorState({
  error,
  onRetry,
  title = "这一页暂时没接上。",
}: {
  error: unknown;
  onRetry?: () => void;
  title?: string;
}) {
  const message =
    error instanceof ApiError
      ? error.message
      : error instanceof Error
        ? error.message
        : "请稍后重试。";
  const requestId = error instanceof ApiError ? error.requestId : undefined;
  return (
    <div className="mt-6 rounded-[18px] bg-paper-raised p-6">
      <h2 className="text-lg font-semibold">{title}</h2>
      <p className="mt-2 text-sm leading-relaxed text-ink-muted">{message}</p>
      {requestId ? (
        <p className="mt-1.5 font-mono text-[11px] text-ink-muted">
          request_id: {requestId}
        </p>
      ) : null}
      {onRetry ? (
        <button
          type="button"
          onClick={onRetry}
          className={`${buttonSecondaryClass} mt-4`}
        >
          重试
        </button>
      ) : null}
    </div>
  );
}

export function EmptyState({
  title,
  copy,
  action,
  icon = "◇",
}: {
  title: string;
  copy?: string;
  action?: ReactNode;
  icon?: string;
}) {
  return (
    <div className="flex flex-col items-center rounded-[24px] bg-paper-raised px-6 py-14 text-center">
      <span
        aria-hidden="true"
        className="inline-flex h-14 w-14 items-center justify-center rounded-[18px] bg-teal-soft text-2xl text-ember-strong"
      >
        {icon}
      </span>
      <h2 className="mt-4 font-display text-2xl font-medium tracking-[-0.03em]">
        {title}
      </h2>
      {copy ? (
        <p className="mt-2 max-w-[480px] text-base leading-[1.65] text-ink-muted">
          {copy}
        </p>
      ) : null}
      {action ? <div className="mt-5">{action}</div> : null}
    </div>
  );
}

export function PermissionNotice({ children }: { children: ReactNode }) {
  return (
    <div className="mt-5 flex items-start gap-2.5 rounded-[12px] bg-paper-deep px-4 py-3 text-sm leading-relaxed text-ink-muted">
      <span aria-hidden="true" className="font-semibold">
        ◌
      </span>
      <span>{children}</span>
    </div>
  );
}

export function CopyButton({
  value,
  label = "复制",
  className,
}: {
  value: string;
  label?: string;
  className?: string;
}) {
  const [copied, setCopied] = useState(false);
  async function copy() {
    try {
      await navigator.clipboard.writeText(value);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1600);
    } catch {
      setCopied(false);
    }
  }
  return (
    <button
      type="button"
      onClick={copy}
      className={
        className ??
        "inline-flex min-h-[34px] items-center rounded-[8px] bg-paper-deep px-2.5 text-xs font-semibold hover:bg-line"
      }
    >
      {copied ? "已复制" : label}
    </button>
  );
}

export function SecretOnce({
  token,
  title = "token 只显示这一次。",
  copy,
  onDone,
  doneLabel = "完成",
}: {
  token: string;
  title?: string;
  copy: string;
  onDone: () => void;
  doneLabel?: string;
}) {
  return (
    <div className="rounded-[14px] bg-warning-soft p-4">
      <p className="text-sm font-semibold text-warning-ink">{title}</p>
      <p className="mt-1 text-[13px] leading-relaxed text-warning-ink">
        {copy}
      </p>
      <div className="mt-3 flex flex-wrap items-center gap-2 rounded-[10px] bg-paper-raised px-3 py-2.5">
        <code className="min-w-0 flex-1 break-all font-mono text-xs">
          {token}
        </code>
        <CopyButton value={token} />
      </div>
      <button
        type="button"
        onClick={onDone}
        className={`${buttonPrimaryClass} mt-4`}
      >
        {doneLabel}
      </button>
    </div>
  );
}

export function StatCard({
  label,
  value,
  detail,
  tone,
}: {
  label: string;
  value: ReactNode;
  detail?: string;
  tone?: Tone;
}) {
  return (
    <div className="rounded-[16px] bg-paper-raised p-4">
      <p className="text-[12px] font-medium text-ink-muted">{label}</p>
      <p
        className={`mt-2 font-display text-[28px] font-medium leading-none tracking-[-0.04em] ${
          tone === "danger"
            ? "text-danger"
            : tone === "warn"
              ? "text-warning-ink"
              : ""
        }`}
      >
        {value}
      </p>
      {detail ? (
        <p className="mt-2 text-[12px] text-ink-muted">{detail}</p>
      ) : null}
    </div>
  );
}

export function InlineError({ children }: { children: ReactNode }) {
  return (
    <div
      role="alert"
      className="mt-4 rounded-[10px] bg-danger-soft px-3 py-2.5 text-sm text-danger"
    >
      {children}
    </div>
  );
}
