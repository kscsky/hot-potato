"use client";

import { useState, type FormEvent } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { MeResponse } from "@/lib/api/types";
import { buttonPrimaryClass, FormError, TextField } from "@/components/ui/form";

export function RegisterForm() {
  const [displayName, setDisplayName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [pending, setPending] = useState(false);

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPending(true);
    setError(null);
    setFieldErrors({});

    try {
      await apiFetch<MeResponse>("/api/auth/register", {
        method: "POST",
        body: { email, password, display_name: displayName },
      });
      window.location.assign("/w/new");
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

  return (
    <form className="mt-7 space-y-4" onSubmit={onSubmit} noValidate>
      <TextField
        id="display_name"
        name="display_name"
        label="显示名称"
        autoComplete="name"
        value={displayName}
        onChange={(event) => setDisplayName(event.target.value)}
        error={fieldErrors.display_name}
        required
      />
      <TextField
        id="email"
        name="email"
        type="email"
        label="邮箱"
        autoComplete="email"
        value={email}
        onChange={(event) => setEmail(event.target.value)}
        error={fieldErrors.email}
        required
      />
      <TextField
        id="password"
        name="password"
        type="password"
        label="密码"
        autoComplete="new-password"
        value={password}
        onChange={(event) => setPassword(event.target.value)}
        error={fieldErrors.password}
        hint="至少 8 个字符。"
        required
      />

      {error ? <FormError>{error}</FormError> : null}

      <button
        type="submit"
        className={`${buttonPrimaryClass} w-full`}
        disabled={pending}
      >
        {pending ? "正在创建账号…" : "创建账号"}
      </button>

      <p className="pt-1 text-sm text-ink-muted">
        已有账号？{" "}
        <a
          className="font-medium text-ink underline decoration-line underline-offset-4 hover:decoration-potato"
          href="/login"
        >
          登录
        </a>
      </p>
    </form>
  );
}
