"use client";

import Link from "next/link";
import { useState, type FormEvent } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { ForgotPasswordResponse } from "@/lib/api/types";
import { AuthBanner } from "@/components/auth/auth-banner";
import { StatePanel } from "@/components/ui/state-panel";
import { buttonPrimaryClass, TextField } from "@/components/ui/form";

const linkClass =
  "font-semibold text-ink-muted underline decoration-line underline-offset-4 hover:text-ink";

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
      <StatePanel
        icon="mail"
        title="链接已发出。"
        actions={
          <Link href="/login" className={buttonPrimaryClass}>
            返回登录
          </Link>
        }
        note={
          result.dev_reset_url ? (
            <a
              className="font-semibold text-ember-strong underline underline-offset-4"
              href={result.dev_reset_url}
            >
              开发环境：立即打开重置链接
            </a>
          ) : null
        }
      >
        如果这个邮箱注册过，重置链接已经在路上，一小时有效。没收到就检查垃圾邮件，或确认邮箱拼写。
      </StatePanel>
    );
  }

  return (
    <>
      {error ? (
        <AuthBanner>
          <strong className="font-semibold">{error}</strong>
        </AuthBanner>
      ) : null}

      <form className="mt-6 space-y-4" onSubmit={onSubmit} noValidate>
        <TextField
          id="email"
          name="email"
          type="email"
          label="注册邮箱"
          autoComplete="email"
          placeholder="you@example.com"
          value={email}
          onChange={(event) => setEmail(event.target.value)}
          error={fieldErrors.email}
          required
        />

        <button
          type="submit"
          className={`${buttonPrimaryClass} w-full`}
          disabled={pending}
        >
          {pending ? "正在发送…" : "发送重置链接"}
        </button>
      </form>

      <div className="mt-4 text-[13px] text-ink-muted">
        想起来了？{" "}
        <Link className={linkClass} href="/login">
          返回登录
        </Link>
      </div>
    </>
  );
}
