"use client";

import type { InputHTMLAttributes, ReactNode } from "react";

type TextFieldProps = InputHTMLAttributes<HTMLInputElement> & {
  id: string;
  label: string;
  error?: string;
  hint?: string;
};

export const inputClass =
  "mt-1.5 w-full rounded-[10px] border border-line bg-paper-raised px-3 py-2.5 text-ink placeholder:text-ink-muted/60 focus:border-potato focus:outline-none";

export function TextField({
  id,
  label,
  error,
  hint,
  className,
  ...props
}: TextFieldProps) {
  const describedBy = error ? `${id}-error` : hint ? `${id}-hint` : undefined;

  return (
    <div className={className}>
      <label htmlFor={id} className="block text-sm font-medium">
        {label}
      </label>
      <input
        id={id}
        aria-invalid={error ? true : undefined}
        aria-describedby={describedBy}
        className={inputClass}
        {...props}
      />
      {hint && !error ? (
        <p id={`${id}-hint`} className="mt-1.5 text-[13px] text-ink-muted">
          {hint}
        </p>
      ) : null}
      {error ? (
        <p id={`${id}-error`} className="mt-1.5 text-sm text-danger">
          {error}
        </p>
      ) : null}
    </div>
  );
}

export function FormError({ children }: { children: ReactNode }) {
  return (
    <div
      role="alert"
      className="mt-5 rounded-[10px] bg-danger-soft px-3 py-2.5 text-sm text-danger"
    >
      {children}
    </div>
  );
}

export const buttonPrimaryClass =
  "inline-flex min-h-[42px] items-center justify-center rounded-[10px] bg-ember px-4 py-2.5 text-sm font-semibold text-white transition-colors hover:bg-ember-strong disabled:cursor-not-allowed disabled:opacity-45";

export const buttonSecondaryClass =
  "inline-flex min-h-[42px] items-center justify-center rounded-[10px] bg-paper-deep px-4 py-2.5 text-sm font-semibold text-ink transition-colors hover:bg-line disabled:cursor-not-allowed disabled:opacity-45";

export const buttonGhostClass =
  "inline-flex min-h-[42px] items-center justify-center rounded-[10px] px-4 py-2.5 text-sm font-semibold text-ink-muted transition-colors hover:bg-paper-deep hover:text-ink disabled:cursor-not-allowed disabled:opacity-45";

export const buttonDangerClass =
  "inline-flex min-h-[42px] items-center justify-center rounded-[10px] bg-danger-soft px-4 py-2.5 text-sm font-semibold text-danger transition-colors hover:bg-danger-soft/70 disabled:cursor-not-allowed disabled:opacity-45";
