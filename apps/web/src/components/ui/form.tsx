"use client";

import type { InputHTMLAttributes, ReactNode } from "react";

type TextFieldProps = InputHTMLAttributes<HTMLInputElement> & {
  id: string;
  label: string;
  error?: string;
  hint?: string;
};

export const inputClass =
  "mt-1.5 w-full rounded-md border border-line bg-paper px-3 py-2.5 text-ink placeholder:text-ink-muted/60";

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
        <p id={`${id}-hint`} className="mt-1.5 text-xs text-ink-muted">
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
      className="mt-5 rounded-md border border-ember/60 bg-ember/10 px-3 py-2.5 text-sm text-danger"
    >
      {children}
    </div>
  );
}

export const buttonPrimaryClass =
  "inline-flex items-center justify-center rounded-md bg-ember px-4 py-2.5 font-medium text-paper-raised hover:bg-ember-strong disabled:cursor-not-allowed disabled:opacity-60";

export const buttonSecondaryClass =
  "inline-flex items-center justify-center rounded-md border border-line bg-paper-raised px-4 py-2.5 font-medium text-ink hover:border-potato disabled:cursor-not-allowed disabled:opacity-60";
