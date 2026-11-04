"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import { buttonPrimaryClass } from "@/components/ui/form";

type State = "idle" | "verifying" | "done" | "error";

export function VerifyEmailClient() {
  const searchParams = useSearchParams();
  const token = searchParams.get("token");
  const [state, setState] = useState<State>(token ? "verifying" : "idle");
  const [message, setMessage] = useState("");
  const started = useRef(false);

  useEffect(() => {
    if (!token || started.current) return;
    started.current = true;

    apiFetch<{ ok: boolean }>("/api/auth/verify-email", {
      method: "POST",
      body: { token },
    })
      .then(() => setState("done"))
      .catch((err) => {
        setMessage(
          err instanceof ApiError ? err.message : "验证失败，请重新获取链接。",
        );
        setState("error");
      });
  }, [token]);

  if (!token) {
    return (
      <div className="mt-7 space-y-4">
        <p className="rounded-lg border border-line bg-paper p-4 text-sm leading-relaxed text-ink-muted">
          这个页面需要邮件里的验证链接。登录后也可以在「账号设置」里重新发送验证邮件。
        </p>
        <Link href="/account" className={`${buttonPrimaryClass} w-full`}>
          前往账号设置
        </Link>
      </div>
    );
  }

  if (state === "verifying") {
    return <p className="mt-7 text-sm text-ink-muted">正在验证…</p>;
  }

  if (state === "done") {
    return (
      <div className="mt-7 space-y-4">
        <p className="rounded-lg border border-line bg-paper p-4 text-sm leading-relaxed">
          邮箱已验证。现在可以创建智能体和运行时了。
        </p>
        <Link href="/w/new" className={`${buttonPrimaryClass} w-full`}>
          继续创建工作区
        </Link>
        <Link
          href="/login"
          className="block text-center text-sm font-medium text-ink underline decoration-line underline-offset-4 hover:decoration-potato"
        >
          去登录
        </Link>
      </div>
    );
  }

  return (
    <div className="mt-7 space-y-4">
      <div
        role="alert"
        className="rounded-md border border-ember/60 bg-ember/10 px-3 py-2.5 text-sm text-danger"
      >
        {message || "验证链接无效或已过期。"}
      </div>
      <Link href="/account" className={`${buttonPrimaryClass} w-full`}>
        重新发送验证邮件
      </Link>
    </div>
  );
}
