"use client";

import { useSearchParams } from "next/navigation";
import { useEffect, useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { Workspace } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import {
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
} from "@/components/ui/form";

export function AcceptInvitationClient() {
  const searchParams = useSearchParams();
  const token = searchParams.get("token");
  const me = useMe();
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<ApiError | null>(null);

  const next = `/invitations/accept?token=${encodeURIComponent(token ?? "")}`;

  useEffect(() => {
    if (me.error instanceof ApiError && me.error.status === 401) {
      window.location.assign(`/login?next=${encodeURIComponent(next)}`);
    }
  }, [me.error, next]);

  async function accept() {
    if (!token) return;
    setPending(true);
    setError(null);
    try {
      const workspace = await apiFetch<Workspace>("/api/invitations/accept", {
        method: "POST",
        body: { token },
      });
      window.location.assign(`/w/${workspace.slug}`);
    } catch (err) {
      setError(
        err instanceof ApiError
          ? err
          : new ApiError(0, {
              code: "unknown",
              message: "出了点问题，请重试。",
            }),
      );
      setPending(false);
    }
  }

  async function switchAccount() {
    try {
      await apiFetch("/api/auth/logout", { method: "POST" });
    } catch {
      // Still move to the login screen.
    }
    window.location.assign(`/login?next=${encodeURIComponent(next)}`);
  }

  if (!token) {
    return (
      <div className="mt-7">
        <FormError>邀请链接缺少 token，请回到邮件里重新打开。</FormError>
      </div>
    );
  }

  if (me.isPending) {
    return <p className="mt-7 text-sm text-ink-muted">正在确认登录状态…</p>;
  }

  if (!me.data) {
    return <p className="mt-7 text-sm text-ink-muted">正在前往登录…</p>;
  }

  return (
    <div className="mt-7 space-y-4">
      <p className="rounded-lg border border-line bg-paper p-4 text-sm leading-relaxed text-ink-muted">
        当前登录邮箱：
        <span className="font-medium text-ink">{me.data.user.email}</span>
        。邀请必须由收到邮件的邮箱接受。
      </p>

      {error ? (
        <div className="space-y-3">
          <FormError>{error.message}</FormError>
          {error.code === "invitation_email_mismatch" ? (
            <button
              type="button"
              className={`${buttonSecondaryClass} w-full`}
              onClick={switchAccount}
            >
              退出并换账号
            </button>
          ) : null}
        </div>
      ) : null}

      <button
        type="button"
        className={`${buttonPrimaryClass} w-full`}
        onClick={accept}
        disabled={pending}
      >
        {pending ? "正在加入…" : "接受邀请"}
      </button>
    </div>
  );
}
