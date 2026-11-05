"use client";

import Link from "next/link";
import { useState, type FormEvent } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { MeResponse } from "@/lib/api/types";
import { usePublicConfig } from "@/lib/api/use-public-config";
import { buttonPrimaryClass, FormError, TextField } from "@/components/ui/form";

export function RegisterForm() {
  const config = usePublicConfig();
  const [displayName, setDisplayName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [pending, setPending] = useState(false);
  const [created, setCreated] = useState<MeResponse | null>(null);

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPending(true);
    setError(null);
    setFieldErrors({});

    try {
      const result = await apiFetch<MeResponse>("/api/auth/register", {
        method: "POST",
        body: { email, password, display_name: displayName },
      });
      setCreated(result);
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

  if (config.data?.demo_mode) {
    return (
      <div className="mt-7 space-y-4">
        <p className="rounded-lg border border-line bg-paper p-4 text-sm leading-relaxed text-ink-muted">
          演示环境不开放注册。请使用管理员提供的演示账号登录。
        </p>
        <Link href="/login" className={`${buttonPrimaryClass} w-full`}>
          去登录
        </Link>
      </div>
    );
  }

  if (created) {
    return (
      <div className="mt-7 space-y-4">
        <div className="rounded-lg border border-line bg-paper p-4">
          <p className="font-medium">账号已创建。</p>
          <p className="mt-2 text-sm leading-relaxed text-ink-muted">
            验证邮件已发送到 {created.user.email}
            。验证邮箱后才能创建智能体和运行时。
          </p>
          {created.dev_verification_url ? (
            <a
              className="mt-3 inline-block font-medium text-ink underline decoration-potato underline-offset-4"
              href={created.dev_verification_url}
            >
              开发环境：立即打开验证链接
            </a>
          ) : null}
        </div>
        <Link href="/w/new" className={`${buttonPrimaryClass} w-full`}>
          先创建工作区
        </Link>
        <p className="text-sm text-ink-muted">
          没收到邮件？登录后在「账号设置」里重新发送。
        </p>
      </div>
    );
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
