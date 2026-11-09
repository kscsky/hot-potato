"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useEffect, useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { Workspace } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { AuthBanner } from "@/components/auth/auth-banner";
import { StatePanel } from "@/components/ui/state-panel";
import { buttonPrimaryClass, buttonSecondaryClass } from "@/components/ui/form";

export function AcceptInvitationClient() {
  const searchParams = useSearchParams();
  const token = searchParams.get("token");
  const me = useMe();
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<ApiError | null>(null);
  const [accepted, setAccepted] = useState<Workspace | null>(null);

  const next = `/invitations/accept?token=${encodeURIComponent(token ?? "")}`;

  useEffect(() => {
    if (!token) return;
    if (me.error instanceof ApiError && me.error.status === 401) {
      window.location.assign(`/login?next=${encodeURIComponent(next)}`);
    }
  }, [me.error, next, token]);

  async function accept() {
    if (!token) return;
    setPending(true);
    setError(null);
    try {
      const workspace = await apiFetch<Workspace>("/api/invitations/accept", {
        method: "POST",
        body: { token },
      });
      setAccepted(workspace);
    } catch (err) {
      setError(
        err instanceof ApiError
          ? err
          : new ApiError(0, {
              code: "unknown",
              message: "出了点问题，请重试。",
            }),
      );
    }
    setPending(false);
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
      <StatePanel
        icon="warning"
        title="邀请链接不完整。"
        actions={
          <Link href="/login" className={buttonPrimaryClass}>
            返回登录
          </Link>
        }
      >
        链接缺少 token，请回到邮件里重新打开邀请。
      </StatePanel>
    );
  }

  if (me.isPending) {
    return (
      <p className="mt-7 text-sm text-ink-muted" role="status">
        正在确认登录状态…
      </p>
    );
  }

  if (!me.data) {
    return (
      <p className="mt-7 text-sm text-ink-muted" role="status">
        正在前往登录…
      </p>
    );
  }

  if (accepted) {
    return (
      <StatePanel
        icon="check"
        title={`已加入 ${accepted.name}。`}
        actions={
          <Link href={`/w/${accepted.slug}`} className={buttonPrimaryClass}>
            进入工作区
          </Link>
        }
      >
        你现在以成员身份加入；轮到你的回合会出现在「我的回合」。
      </StatePanel>
    );
  }

  if (error?.code === "invalid_invitation") {
    return (
      <StatePanel
        icon="warning"
        title="邀请已失效。"
        actions={
          <Link href="/login" className={buttonSecondaryClass}>
            返回登录
          </Link>
        }
      >
        这条邀请超过七天或已被撤销。让工作区的管理员重新发一条。
      </StatePanel>
    );
  }

  return (
    <div className="mt-7 space-y-4">
      <div className="rounded-[14px] border border-line bg-paper p-4 text-sm">
        <div className="flex items-center justify-between gap-4">
          <span className="text-ink-muted">当前登录</span>
          <strong className="min-w-0 truncate font-medium">
            {me.data.user.email}
          </strong>
        </div>
        <p className="mt-2 leading-relaxed text-ink-muted">
          邀请必须由收到邮件的邮箱接受；如果邮箱不一致，可以退出后换账号。
        </p>
      </div>

      {error ? (
        <AuthBanner>
          <strong className="font-semibold">{error.message}</strong>
          {error.code === "invitation_email_mismatch" ? (
            <button
              type="button"
              className={`${buttonSecondaryClass} mt-3 w-full`}
              onClick={switchAccount}
            >
              退出并换账号
            </button>
          ) : null}
        </AuthBanner>
      ) : null}

      <button
        type="button"
        className={`${buttonPrimaryClass} w-full`}
        onClick={accept}
        disabled={pending}
      >
        {pending ? "正在加入…" : "接受邀请"}
      </button>
      <div className="text-center text-[13px] text-ink-muted">
        <button
          type="button"
          onClick={switchAccount}
          className="font-semibold underline decoration-line underline-offset-4 hover:text-ink"
        >
          不是这个账号？退出并换账号
        </button>
      </div>
    </div>
  );
}
