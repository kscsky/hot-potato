"use client";

import Link from "next/link";
import { useState, type FormEvent } from "react";
import { API_BASE_URL, ApiError, apiFetch } from "@/lib/api/client";
import type { MeResponse } from "@/lib/api/types";
import { usePublicConfig } from "@/lib/api/use-public-config";
import { buttonPrimaryClass, FormError, TextField } from "@/components/ui/form";

export function DeviceLoginForm({ next }: { next: string }) {
  const config = usePublicConfig();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [pending, setPending] = useState(false);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPending(true);
    setError(null);
    setFieldErrors({});
    try {
      const result = await apiFetch<MeResponse>("/api/auth/login", {
        method: "POST",
        body: { email, password },
      });
      const target = result.memberships[0]
        ? next.includes("mobile")
          ? "/mobile"
          : "/desktop"
        : "/account";
      window.location.assign(target);
    } catch (err) {
      if (err instanceof ApiError) {
        setError(err.message);
        setFieldErrors(err.fields);
      } else {
        setError("无法连接实例，请检查服务地址。");
      }
      setPending(false);
    }
  }

  return (
    <form className="mt-6 space-y-3.5" onSubmit={submit} noValidate>
      <div>
        <label
          htmlFor="device-instance"
          className="block text-[12px] font-semibold"
        >
          实例地址
        </label>
        <input
          id="device-instance"
          value={API_BASE_URL}
          readOnly
          className="mt-1 w-full rounded-[9px] border border-line bg-paper px-3 py-2.5 text-[13px] text-ink-muted"
        />
        <p className="mt-1 text-[11px] text-ink-muted">
          由客户端构建时固定；自部署时指向你的 API 地址。
        </p>
      </div>
      <TextField
        id="device-email"
        type="email"
        label="邮箱"
        value={email}
        onChange={(event) => setEmail(event.target.value)}
        error={fieldErrors.email}
        autoComplete="email"
      />
      <TextField
        id="device-password"
        type="password"
        label="密码"
        value={password}
        onChange={(event) => setPassword(event.target.value)}
        error={fieldErrors.password}
        autoComplete="current-password"
      />
      {error ? <FormError>{error}</FormError> : null}
      <button
        type="submit"
        className={`${buttonPrimaryClass} w-full`}
        disabled={pending}
      >
        {pending ? "正在登录…" : "登录"}
      </button>
      <div className="flex items-center justify-between text-[12px]">
        <Link
          href={`/login/sso?email=${encodeURIComponent(email)}`}
          className="font-semibold text-ink-muted underline decoration-line underline-offset-4"
        >
          用 SSO 登录
        </Link>
        {config.data?.demo_mode ? (
          <span className="text-ink-muted">演示环境</span>
        ) : (
          <Link href="/register" className="text-ink-muted">
            创建账号
          </Link>
        )}
      </div>
      <p className="text-[11px] leading-relaxed text-ink-muted">
        客户端只保存 session token；Runtime token 只存在 daemon
        机器的系统钥匙串。
      </p>
    </form>
  );
}
