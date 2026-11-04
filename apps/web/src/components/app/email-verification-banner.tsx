"use client";

import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { ResendVerificationResponse, User } from "@/lib/api/types";

export function EmailVerificationBanner({ user }: { user: User }) {
  const [pending, setPending] = useState(false);
  const [message, setMessage] = useState<string | null>(null);
  const [devURL, setDevURL] = useState<string | null>(null);

  if (user.email_verified) return null;

  async function resend() {
    setPending(true);
    setMessage(null);
    try {
      const result = await apiFetch<ResendVerificationResponse>(
        "/api/me/email-verification/resend",
        { method: "POST" },
      );
      setMessage("验证邮件已重新发送。");
      setDevURL(result.dev_verification_url ?? null);
    } catch (err) {
      if (err instanceof ApiError && err.code === "already_verified") {
        window.location.reload();
        return;
      }
      setMessage(
        err instanceof ApiError ? err.message : "发送失败，请稍后重试。",
      );
    }
    setPending(false);
  }

  return (
    <div className="mb-6 rounded-lg border border-potato/40 bg-potato/10 px-4 py-3 text-sm">
      <p className="font-medium">邮箱还没有验证。</p>
      <p className="mt-1 text-ink-muted">
        验证前可以浏览工作区，但不能创建智能体和运行时。
      </p>
      <div className="mt-3 flex flex-wrap items-center gap-3">
        <button
          type="button"
          onClick={resend}
          disabled={pending}
          className="rounded-md border border-line bg-paper-raised px-3 py-1.5 font-medium hover:border-potato disabled:opacity-60"
        >
          {pending ? "正在发送…" : "重新发送验证邮件"}
        </button>
        {devURL ? (
          <a
            className="font-medium text-ink underline decoration-potato underline-offset-4"
            href={devURL}
          >
            开发环境：立即验证
          </a>
        ) : null}
      </div>
      {message ? <p className="mt-2 text-ink-muted">{message}</p> : null}
    </div>
  );
}
