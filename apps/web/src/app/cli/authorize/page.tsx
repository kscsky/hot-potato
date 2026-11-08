"use client";

import Link from "next/link";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import { useMe } from "@/lib/auth/use-me";
import { PotatoMark } from "@/components/brand/potato-mark";
import {
  buttonDangerClass,
  buttonPrimaryClass,
  FormError,
  inputClass,
} from "@/components/ui/form";
import { Pill } from "@/components/ui/platform";

export default function CLIAuthorizePage() {
  const me = useMe();
  const [code, setCode] = useState("");
  const [workspaceId, setWorkspaceId] = useState("");
  const [status, setStatus] = useState<"idle" | "approved" | "denied">("idle");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const workspace =
    me.data?.memberships.find((item) => item.workspace_id === workspaceId) ??
    (workspaceId ? undefined : me.data?.memberships[0]);

  async function approve() {
    if (!workspace) return;
    setBusy(true);
    setError(null);
    try {
      await apiFetch("/api/cli/authorize", {
        method: "POST",
        body: { user_code: code, workspace_id: workspace.workspace_id },
      });
      setStatus("approved");
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "授权失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  async function deny() {
    setBusy(true);
    setError(null);
    try {
      await apiFetch("/api/cli/deny", {
        method: "POST",
        body: { user_code: code },
      });
      setStatus("denied");
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "拒绝失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="product-theme flex min-h-dvh items-center justify-center bg-paper px-4 py-10 text-ink">
      <div className="w-full max-w-[560px]">
        <div className="flex items-center justify-center gap-2">
          <PotatoMark className="h-9 w-9" />
          <span className="font-display text-xl font-semibold">Hot Potato</span>
        </div>
        <div className="mt-7 rounded-[22px] bg-paper-raised p-6 sm:p-8">
          {status === "approved" ? (
            <div className="text-center">
              <span className="inline-flex h-14 w-14 items-center justify-center rounded-full bg-success-soft text-2xl text-leaf">
                ✓
              </span>
              <h1 className="mt-4 font-display text-3xl font-medium tracking-[-0.04em]">
                设备已授权。
              </h1>
              <p className="mt-2 text-sm leading-relaxed text-ink-muted">
                可以回到终端继续。CLI
                会在一分钟内拿到访问令牌；如果超时，重新运行登录命令。
              </p>
              <Link
                href="/cli/docs"
                className="mt-5 inline-flex text-sm font-semibold text-ember-strong"
              >
                查看 CLI 命令 →
              </Link>
            </div>
          ) : status === "denied" ? (
            <div className="text-center">
              <span className="inline-flex h-14 w-14 items-center justify-center rounded-full bg-danger-soft text-2xl text-danger">
                ×
              </span>
              <h1 className="mt-4 font-display text-3xl font-medium tracking-[-0.04em]">
                已拒绝授权。
              </h1>
              <p className="mt-2 text-sm leading-relaxed text-ink-muted">
                终端会收到 access_denied。需要时重新运行登录命令生成新的设备码。
              </p>
              <button
                type="button"
                onClick={() => {
                  setStatus("idle");
                  setCode("");
                }}
                className={`${buttonPrimaryClass} mt-5`}
              >
                授权另一台设备
              </button>
            </div>
          ) : (
            <>
              <div className="flex items-center justify-between gap-3">
                <Pill tone="info">设备授权</Pill>
                <span className="text-[12px] text-ink-muted">
                  10 分钟内有效
                </span>
              </div>
              <h1 className="mt-4 font-display text-[clamp(30px,5vw,42px)] font-medium leading-[1.08] tracking-[-0.04em]">
                授权这台设备？
              </h1>
              <p className="mt-2 text-sm leading-relaxed text-ink-muted">
                输入终端显示的设备码。授权后 CLI
                可以读取工作区、创建任务和评论、触发运行与发送 Chat 消息。
              </p>

              {!me.data ? (
                <div className="mt-5 rounded-[12px] bg-warning-soft px-4 py-3 text-sm text-warning-ink">
                  请先登录，再确认设备码。{" "}
                  <Link
                    href={`/login?next=${encodeURIComponent("/cli/authorize")}`}
                    className="font-semibold underline underline-offset-4"
                  >
                    去登录
                  </Link>
                </div>
              ) : null}
              {error ? <FormError>{error}</FormError> : null}

              <label className="mt-5 block text-[13px] font-semibold">
                设备码
                <input
                  value={code}
                  onChange={(event) =>
                    setCode(event.target.value.toUpperCase())
                  }
                  placeholder="ABCD-EFGH"
                  autoComplete="one-time-code"
                  className={`${inputClass} font-mono text-lg tracking-[0.2em]`}
                />
              </label>

              <label className="mt-4 block text-[13px] font-semibold">
                默认工作区
                <select
                  value={workspace?.workspace_id ?? ""}
                  onChange={(event) => setWorkspaceId(event.target.value)}
                  className={inputClass}
                >
                  {(me.data?.memberships ?? []).map((item) => (
                    <option key={item.workspace_id} value={item.workspace_id}>
                      {item.workspace_name} · /w/{item.workspace_slug}
                    </option>
                  ))}
                </select>
              </label>

              <div className="mt-4 rounded-[12px] bg-paper p-3 text-[12px] text-ink-muted">
                <p className="font-semibold text-ink">将授予的权限</p>
                <ul className="mt-1.5 space-y-1">
                  <li>· 读取工作区、任务和评论</li>
                  <li>· 创建任务、评论、交棒</li>
                  <li>· 触发运行和 Chat 消息</li>
                </ul>
              </div>

              <div className="mt-5 flex flex-wrap gap-2.5">
                <button
                  type="button"
                  onClick={approve}
                  disabled={!me.data || !code.trim() || !workspace || busy}
                  className={buttonPrimaryClass}
                >
                  {busy ? "处理中…" : "授权这台设备"}
                </button>
                <button
                  type="button"
                  onClick={deny}
                  disabled={!me.data || !code.trim() || busy}
                  className={buttonDangerClass}
                >
                  拒绝
                </button>
              </div>
              <p className="mt-4 text-[11px] text-ink-muted">
                设备码只能使用一次。授权后会在账户设备列表里留下记录，可随时撤销。
              </p>
            </>
          )}
        </div>
        <p className="mt-4 text-center text-[12px] text-ink-muted">
          不是你在登录？直接关闭这个页面，不会有任何授权。
        </p>
      </div>
    </div>
  );
}
