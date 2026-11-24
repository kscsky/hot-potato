"use client";

import { useEffect, useId, useRef, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";

type DangerConfirmIcon = "delete" | "archive" | "agent" | "retry";
type IconName = DangerConfirmIcon | "change" | "check" | "close" | "info";

export type DangerConfirmDialogProps = {
  open: boolean;
  title: string;
  description: string;
  targetTitle: string;
  targetMeta?: string;
  impacts: string[];
  retained: string[];
  alternative: ReactNode;
  confirmLabel: string;
  acknowledgeLabel?: string;
  footnote?: string;
  icon: DangerConfirmIcon;
  pending?: boolean;
  error?: string | null;
  onCancel: () => void;
  onConfirm: () => void;
};

function Icon({ name }: { name: IconName }) {
  const paths: Record<IconName, ReactNode> = {
    delete: (
      <>
        <path d="M4 7h16M9 7V4h6v3M6 7l1 14h10l1-14M10 11v6M14 11v6" />
      </>
    ),
    archive: (
      <path d="M4 7v12a1 1 0 0 0 1 1h14a1 1 0 0 0 1-1V7M3 3h18v4H3zM9 11h6" />
    ),
    agent: (
      <>
        <rect x="4" y="6" width="16" height="14" rx="3" />
        <path d="M12 2v4M8 11h.01M16 11h.01M8 15c2.7 2 5.3 2 8 0" />
      </>
    ),
    retry: <path d="M3 12a9 9 0 1 0 3-6.7L3 8M3 3v5h5M12 7v5l3 2" />,
    change: <path d="M12 3 2.8 19h18.4L12 3ZM12 9v4M12 16h.01" />,
    check: <path d="m8 12 2.5 2.5L16 9" />,
    close: <path d="m6 6 12 12M18 6 6 18" />,
    info: (
      <>
        <circle cx="12" cy="12" r="9" />
        <path d="M12 11v6M12 7h.01" />
      </>
    ),
  };
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.7"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      className="h-full w-full"
    >
      {paths[name]}
    </svg>
  );
}

function EffectList({
  title,
  items,
  retained,
}: {
  title: string;
  items: string[];
  retained?: boolean;
}) {
  return (
    <div>
      <h3 className="flex items-center gap-2 text-[12px] font-bold text-ink">
        <span className={`h-4 w-4 ${retained ? "text-leaf" : "text-danger"}`}>
          <Icon name={retained ? "check" : "change"} />
        </span>
        {title}
      </h3>
      <ul className="mt-2.5 grid gap-2">
        {items.map((item) => (
          <li
            key={item}
            className="relative pl-3.5 text-[12px] leading-[1.65] text-ink-muted before:absolute before:left-0 before:top-[8px] before:h-1 before:w-1 before:rounded-full before:bg-ink-muted/60"
          >
            {item}
          </li>
        ))}
      </ul>
    </div>
  );
}

function DangerConfirmDialogContent({
  title,
  description,
  targetTitle,
  targetMeta,
  impacts,
  retained,
  alternative,
  confirmLabel,
  acknowledgeLabel,
  footnote,
  icon,
  pending = false,
  error,
  onCancel,
  onConfirm,
}: Omit<DangerConfirmDialogProps, "open">) {
  const dialogRef = useRef<HTMLElement>(null);
  const cancelRef = useRef<HTMLButtonElement>(null);
  const onCancelRef = useRef(onCancel);
  const [acknowledged, setAcknowledged] = useState(false);
  const titleId = useId();
  const descriptionId = useId();

  useEffect(() => {
    onCancelRef.current = onCancel;
  }, [onCancel]);

  useEffect(() => {
    const previousFocus =
      document.activeElement instanceof HTMLElement
        ? document.activeElement
        : null;
    const previousOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    cancelRef.current?.focus();

    function onKeyDown(event: KeyboardEvent) {
      if (event.key === "Escape") {
        event.preventDefault();
        onCancelRef.current();
        return;
      }
      if (event.key !== "Tab") return;
      const focusable = dialogRef.current?.querySelectorAll<HTMLElement>(
        'button:not([disabled]), input:not([disabled]), [tabindex]:not([tabindex="-1"])',
      );
      if (!focusable?.length) return;
      const first = focusable[0];
      const last = focusable[focusable.length - 1];
      if (event.shiftKey && document.activeElement === first) {
        event.preventDefault();
        last.focus();
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault();
        first.focus();
      }
    }

    document.addEventListener("keydown", onKeyDown);
    return () => {
      document.body.style.overflow = previousOverflow;
      document.removeEventListener("keydown", onKeyDown);
      if (previousFocus?.isConnected) previousFocus.focus();
    };
  }, []);

  if (typeof document === "undefined") return null;

  return createPortal(
    <div
      className="fixed inset-0 z-[80] flex items-center justify-center overflow-y-auto bg-[#172b33]/45 p-3 backdrop-blur-[1.5px] sm:p-7"
      onClick={(event) => {
        if (event.target === event.currentTarget) onCancel();
      }}
    >
      <section
        ref={dialogRef}
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        aria-describedby={descriptionId}
        className="max-h-[calc(100dvh-24px)] w-full max-w-[570px] overflow-y-auto rounded-[16px] bg-paper-raised shadow-[0_26px_80px_rgba(10,30,36,0.3)] sm:max-h-[calc(100dvh-56px)]"
      >
        <div className="p-5 sm:px-[26px] sm:pb-[22px] sm:pt-[25px]">
          <div className="flex items-start gap-3">
            <span
              className={`grid h-[42px] w-[42px] flex-none place-items-center rounded-[12px] p-[10px] ${
                icon === "archive"
                  ? "bg-warning-soft text-[#8a5b13]"
                  : "bg-danger-soft text-danger"
              }`}
            >
              <Icon name={icon} />
            </span>
            <div className="min-w-0 flex-1">
              <h2
                id={titleId}
                className="text-[20px] font-semibold leading-[1.4] tracking-[-0.015em] text-ink"
              >
                {title}
              </h2>
              <p
                id={descriptionId}
                className="mt-1.5 text-[12px] leading-[1.65] text-ink-muted"
              >
                {description}
              </p>
            </div>
            <button
              type="button"
              aria-label="取消并关闭"
              onClick={onCancel}
              className="-mr-2 -mt-1 grid h-9 w-9 flex-none place-items-center rounded-[9px] p-2 text-ink-muted transition-colors hover:bg-paper-deep hover:text-ink"
            >
              <Icon name="close" />
            </button>
          </div>

          <div className="mt-5 rounded-[11px] bg-paper-deep px-[15px] py-[13px]">
            <strong className="block break-words text-[13px] font-semibold text-ink">
              {targetTitle}
            </strong>
            {targetMeta ? (
              <span className="mt-1 block break-words text-[12px] leading-[1.55] text-ink-muted">
                {targetMeta}
              </span>
            ) : null}
          </div>

          <div className="mt-5 grid gap-4 sm:grid-cols-2 sm:gap-6">
            <EffectList title="会发生什么" items={impacts} />
            <EffectList title="什么会保留" items={retained} retained />
          </div>

          <p className="mt-5 flex items-start gap-2 border-t border-line pt-4 text-[12px] leading-[1.65] text-ink-muted">
            <span className="mt-0.5 h-4 w-4 flex-none text-potato">
              <Icon name="info" />
            </span>
            <span>{alternative}</span>
          </p>

          {acknowledgeLabel ? (
            <label className="mt-4 flex cursor-pointer items-start gap-2.5 rounded-[10px] border border-[#e6c5c1] bg-[#fdf7f6] px-[13px] py-3 text-[12px] leading-[1.6] text-[#753f3b]">
              <input
                type="checkbox"
                checked={acknowledged}
                disabled={pending}
                onChange={(event) => setAcknowledged(event.target.checked)}
                className="mt-0.5 h-4 w-4 flex-none accent-danger"
              />
              <span>{acknowledgeLabel}</span>
            </label>
          ) : null}

          {error ? (
            <p
              role="alert"
              className="mt-4 rounded-[10px] bg-danger-soft px-3 py-2.5 text-[12px] leading-relaxed text-danger"
            >
              {error}
            </p>
          ) : null}
        </div>

        <footer className="flex flex-wrap items-center justify-end gap-2.5 border-t border-line bg-paper px-5 py-4 sm:px-[26px]">
          {footnote ? (
            <span className="w-full text-[12px] text-ink-muted sm:mr-auto sm:w-auto">
              {footnote}
            </span>
          ) : null}
          <button
            ref={cancelRef}
            type="button"
            onClick={onCancel}
            className="min-h-[42px] flex-1 rounded-[10px] border border-line-strong bg-paper-raised px-4 py-2 text-[12px] font-semibold text-ink transition-colors hover:bg-paper-deep sm:flex-none"
          >
            取消
          </button>
          <button
            type="button"
            disabled={pending || (Boolean(acknowledgeLabel) && !acknowledged)}
            onClick={onConfirm}
            className="min-h-[42px] flex-1 rounded-[10px] bg-danger px-4 py-2 text-[12px] font-semibold text-white transition-colors hover:bg-[#9f3d38] disabled:cursor-not-allowed disabled:bg-[#d8b3b0] sm:flex-none"
          >
            {pending ? "正在提交…" : confirmLabel}
          </button>
        </footer>
      </section>
    </div>,
    document.body,
  );
}

export function DangerConfirmDialog({
  open,
  ...props
}: DangerConfirmDialogProps) {
  if (!open) return null;
  return <DangerConfirmDialogContent {...props} />;
}
