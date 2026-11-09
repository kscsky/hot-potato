"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { ResendVerificationResponse } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { AuthBanner } from "@/components/auth/auth-banner";
import { StatePanel } from "@/components/ui/state-panel";
import { buttonPrimaryClass, buttonSecondaryClass } from "@/components/ui/form";

type State = "idle" | "verifying" | "done" | "error";

export function VerifyEmailClient() {
  const searchParams = useSearchParams();
  const me = useMe();
  const token = searchParams.get("token");
  const [state, setState] = useState<State>(token ? "verifying" : "idle");
  const [message, setMessage] = useState("");
  const [resendPending, setResendPending] = useState(false);
  const [resendNote, setResendNote] = useState<string | null>(null);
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

  async function resend() {
    setResendPending(true);
    setResendNote(null);
    try {
      const result = await apiFetch<ResendVerificationResponse>(
        "/api/me/email-verification/resend",
        { method: "POST" },
      );
      setResendNote(
        result.dev_verification_url
          ? `验证邮件已重发。开发环境可直接打开新链接。`
          : "验证邮件已重发，新链接一小时有效，旧链接同时作废。",
      );
    } catch (err) {
      if (err instanceof ApiError && err.code === "already_verified") {
        setState("done");
      } else if (err instanceof ApiError && err.status === 401) {
        window.location.assign("/login?next=%2Faccount");
      } else {
        setResendNote(
          err instanceof ApiError ? err.message : "发送失败，请稍后重试。",
        );
      }
    }
    setResendPending(false);
  }

  if (!token && state === "idle") {
    return (
      <>
        {resendNote ? (
          <AuthBanner tone="success" role="status">
            {resendNote}
          </AuthBanner>
        ) : null}
        <StatePanel
          icon="mail"
          title="打开邮件里的链接。"
          actions={
            <>
              <button
                type="button"
                onClick={resend}
                disabled={resendPending}
                className={buttonPrimaryClass}
              >
                {resendPending ? "正在发送…" : "重发验证邮件"}
              </button>
              <Link href="/account" className={buttonSecondaryClass}>
                前往账号设置
              </Link>
            </>
          }
          note="邮件来自 noreply；没收到先查垃圾邮件。"
        >
          验证通过后才能创建或加入工作区。如果已经登录，也可以在账号设置里重新发送验证邮件。
        </StatePanel>
      </>
    );
  }

  if (state === "verifying") {
    return (
      <p className="mt-7 text-sm text-ink-muted" role="status">
        正在验证…
      </p>
    );
  }

  if (state === "done") {
    const workspace = me.data?.memberships[0];
    return (
      <StatePanel
        icon="check"
        title="邮箱已验证。"
        actions={
          <>
            <Link
              href={workspace ? `/w/${workspace.workspace_slug}` : "/login"}
              className={buttonPrimaryClass}
            >
              {workspace ? "进入工作区" : "去登录"}
            </Link>
            <Link href="/account" className={buttonSecondaryClass}>
              账号设置
            </Link>
          </>
        }
      >
        你的工作区已经准备好了；也可以接受邀请加入别人的工作区。
      </StatePanel>
    );
  }

  return (
    <StatePanel
      icon="warning"
      title="链接无效或已过期。"
      actions={
        <>
          <Link href="/account" className={buttonPrimaryClass}>
            重新发送验证邮件
          </Link>
          <Link href="/login" className={buttonSecondaryClass}>
            返回登录
          </Link>
        </>
      }
    >
      {message || "验证链接无效或已过期，请重新获取。"}
    </StatePanel>
  );
}
