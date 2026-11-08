"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useState, type FormEvent } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import {
  buttonPrimaryClass,
  FormError,
  inputClass,
} from "@/components/ui/form";
import { Pill } from "@/components/ui/platform";

export function SSOLoginForm() {
  const searchParams = useSearchParams();
  const [org, setOrg] = useState(searchParams.get("org") ?? "");
  const [email, setEmail] = useState(searchParams.get("email") ?? "");
  const [error, setError] = useState<string | null>(
    searchParams.get("error") === "access_denied"
      ? "身份提供商拒绝了这次登录。"
      : null,
  );
  const [busy, setBusy] = useState(false);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const result = await apiFetch<{ authorize_url: string }>(
        `/api/auth/sso/${encodeURIComponent(org)}/start?email=${encodeURIComponent(email)}`,
      );
      window.location.assign(result.authorize_url);
    } catch (err) {
      setError(
        err instanceof ApiError
          ? err.message
          : "无法连接企业登录，请检查组织标识。",
      );
      setBusy(false);
    }
  }

  return (
    <form className="mt-7 space-y-4" onSubmit={submit} noValidate>
      {error ? <FormError>{error}</FormError> : null}
      <div>
        <label htmlFor="sso-org" className="block text-sm font-medium">
          组织标识
        </label>
        <input
          id="sso-org"
          value={org}
          onChange={(event) => setOrg(event.target.value)}
          placeholder="例如 spud-lab"
          className={inputClass}
          required
        />
      </div>
      <div>
        <label htmlFor="sso-email" className="block text-sm font-medium">
          公司邮箱
        </label>
        <input
          id="sso-email"
          type="email"
          value={email}
          onChange={(event) => setEmail(event.target.value)}
          placeholder="you@company.com"
          className={inputClass}
          required
        />
        <p className="mt-1.5 text-[12px] text-ink-muted">
          邮箱域名必须已经由组织验证。
        </p>
      </div>
      <div className="flex flex-wrap gap-1.5">
        <Pill tone="info">自动加入默认工作区</Pill>
        <Pill>JIT 用户</Pill>
        <Pill>12 小时会话</Pill>
      </div>
      <button
        type="submit"
        className={`${buttonPrimaryClass} w-full`}
        disabled={busy || !org.trim() || !email.trim()}
      >
        {busy ? "正在跳转…" : "用公司账号继续"}
      </button>
      <p className="text-center text-[12px] text-ink-muted">
        组织所有者仍可使用密码登录作为 break-glass。
      </p>
      <div className="text-center">
        <Link
          href="/login"
          className="text-sm font-semibold text-ink-muted underline decoration-line underline-offset-4 hover:text-ink"
        >
          返回普通登录
        </Link>
      </div>
    </form>
  );
}
