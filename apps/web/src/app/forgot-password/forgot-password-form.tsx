"use client";

import { useState, type FormEvent } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { ForgotPasswordResponse } from "@/lib/api/types";
import { buttonPrimaryClass, FormError, TextField } from "@/components/ui/form";

export function ForgotPasswordForm() {
  const [email, setEmail] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ForgotPasswordResponse | null>(null);

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPending(true);
    setError(null);
    setFieldErrors({});

    try {
      const response = await apiFetch<ForgotPasswordResponse>(
        "/api/auth/password/forgot",
        { method: "POST", body: { email } },
      );
      setResult(response);
    } catch (err) {
      if (err instanceof ApiError) {
        setError(err.message);
        setFieldErrors(err.fields);
      } else {
        setError("出了点问题，请重试。");
      }
      setPending(false);
    }
  }

  if (result) {
    return (
      <div className="mt-7 space-y-4">
        <p className="rounded-lg border border-line bg-paper p-4 text-sm leading-relaxed">
          {result.message}
        </p>
        {result.dev_reset_url ? (
          <a
            className="block font-medium text-ink underline decoration-potato underline-offset-4"
            href={result.dev_reset_url}
          >
            开发环境：立即打开重置链接
          </a>
        ) : null}
      </div>
    );
  }

  return (
    <form className="mt-7 space-y-4" onSubmit={onSubmit} noValidate>
      <TextField
        id="email"
        name="email"
        type="email"
        label="注册邮箱"
        autoComplete="email"
        value={email}
        onChange={(event) => setEmail(event.target.value)}
        error={fieldErrors.email}
        required
      />

      {error ? <FormError>{error}</FormError> : null}

      <button
        type="submit"
        className={`${buttonPrimaryClass} w-full`}
        disabled={pending}
      >
        {pending ? "正在发送…" : "发送重置链接"}
      </button>
    </form>
  );
}
