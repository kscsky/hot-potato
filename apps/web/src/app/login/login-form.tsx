"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useState, type FormEvent } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { MeResponse } from "@/lib/api/types";
import { usePublicConfig } from "@/lib/api/use-public-config";
import { buttonPrimaryClass, FormError, TextField } from "@/components/ui/form";

function safeNext(value: string | null): string | null {
  if (!value) return null;
  if (!value.startsWith("/") || value.startsWith("//")) return null;
  return value;
}

export function LoginForm() {
  const searchParams = useSearchParams();
  const config = usePublicConfig();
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
      const result = await apiFetch<MeResponse>("/api/auth/login", {
        method: "POST",
        body: { email, password },
      });
      const next = safeNext(searchParams.get("next"));
      const target =
        next ??
        (result.memberships[0]
          ? `/w/${result.memberships[0].workspace_slug}`
          : "/w/new");
      window.location.assign(target);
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
        autoComplete="current-password"
        value={password}
        onChange={(event) => setPassword(event.target.value)}
        error={fieldErrors.password}
        required
      />

      {error ? <FormError>{error}</FormError> : null}

      <button
        type="submit"
        className={`${buttonPrimaryClass} w-full`}
        disabled={pending}
      >
        {pending ? "正在接住…" : "接住这颗土豆"}
      </button>

      {config.data?.demo_mode ? (
        <p className="pt-1 text-sm text-ink-muted">
          演示环境使用管理员提供的账号登录。需要自己的空间？请在本机自部署。
        </p>
      ) : (
        <div className="flex flex-wrap items-center justify-between gap-2 pt-1 text-sm text-ink-muted">
          <p>
            第一次来？{" "}
            <Link
              className="font-medium text-ink underline decoration-line underline-offset-4 hover:decoration-potato"
              href="/register"
            >
              创建账号
            </Link>
          </p>
          <Link
            className="font-medium text-ink underline decoration-line underline-offset-4 hover:decoration-potato"
            href="/forgot-password"
          >
            忘记密码
          </Link>
        </div>
      )}
      <div className="text-center text-[12px] text-ink-muted">
        <Link
          href="/login/sso"
          className="font-medium underline decoration-line underline-offset-4 hover:text-ink"
        >
          使用组织 SSO 登录
        </Link>
      </div>
    </form>
  );
}
