"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useState, type FormEvent } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { MeResponse } from "@/lib/api/types";
import { usePublicConfig } from "@/lib/api/use-public-config";
import { buttonPrimaryClass, TextField } from "@/components/ui/form";

function safeNext(value: string | null): string | null {
  if (!value) return null;
  if (!value.startsWith("/") || value.startsWith("//")) return null;
  return value;
}

const linkClass =
  "font-semibold text-ink-muted underline decoration-line underline-offset-4 hover:text-ink";

export function LoginForm() {
  const searchParams = useSearchParams();
  const config = usePublicConfig();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [authFailed, setAuthFailed] = useState(false);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [pending, setPending] = useState(false);

  const demoMode = Boolean(config.data?.demo_mode);

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPending(true);
    setError(null);
    setAuthFailed(false);
    setFieldErrors({});

    try {
      const result = await apiFetch<MeResponse>("/api/auth/login", {
        method: "POST",
        body: { email, password },
      });
      const next = safeNext(searchParams.get("next"));
      const target =
        next ??
        (result.memberships[0]
          ? `/w/${result.memberships[0].workspace_slug}`
          : "/account");
      window.location.assign(target);
    } catch (err) {
      if (err instanceof ApiError) {
        setError(err.message);
        setAuthFailed(err.status === 401 || err.status === 403);
        setFieldErrors(err.fields);
      } else {
        setError("出了点问题，请重试。");
      }
      setPending(false);
    }
  }

  return (
    <>
      {demoMode ? (
        <div
          role="note"
          className="mt-6 flex items-start gap-2.5 rounded-[12px] bg-teal-soft px-3.5 py-3 text-sm leading-relaxed text-[#244e53]"
        >
          <span
            aria-hidden="true"
            className="mt-px flex h-4 w-4 shrink-0 items-center justify-center rounded-full bg-[#cfdfe0] text-[11px] font-semibold"
          >
            i
          </span>
          <p>
            <strong className="font-semibold">演示模式。</strong>
            请用管理员提供的账号登录；想要自己的空间，在本机自部署即可。
          </p>
        </div>
      ) : null}

      {error ? (
        <div
          role="alert"
          className="mt-6 flex items-start gap-2.5 rounded-[12px] bg-danger-soft px-3.5 py-3 text-sm leading-relaxed text-[#7f3733]"
        >
          <span
            aria-hidden="true"
            className="mt-px flex h-4 w-4 shrink-0 items-center justify-center rounded-full bg-[#eccfca] text-[11px] font-semibold"
          >
            !
          </span>
          <p>
            <strong className="font-semibold">{error}</strong>
            {authFailed
              ? " 连续 5 次失败会锁定 10 分钟；确认无误可重置密码。"
              : null}
          </p>
        </div>
      ) : null}

      <form className="mt-6 space-y-4" onSubmit={onSubmit} noValidate>
        <TextField
          id="email"
          name="email"
          type="email"
          label="邮箱"
          autoComplete="email"
          placeholder="you@example.com"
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
          autoComplete="current-password"
          placeholder="••••••••"
          value={password}
          onChange={(event) => setPassword(event.target.value)}
          error={fieldErrors.password}
          required
        />

        <button
          type="submit"
          className={`${buttonPrimaryClass} w-full`}
          disabled={pending}
        >
          {pending ? "正在接住…" : "接住这颗土豆"}
        </button>
      </form>

      {demoMode ? null : (
        <>
          <div className="mt-4 flex flex-wrap items-center justify-between gap-2 text-[13px] text-ink-muted">
            <p>
              第一次来？{" "}
              <Link className={linkClass} href="/register">
                创建账号
              </Link>
            </p>
            <Link className={linkClass} href="/forgot-password">
              忘记密码
            </Link>
          </div>
          <p className="mt-4 text-center text-[13px]">
            <Link className={linkClass} href="/login/sso">
              使用组织 SSO 登录
            </Link>
          </p>
        </>
      )}
    </>
  );
}
