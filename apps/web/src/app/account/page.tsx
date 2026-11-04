"use client";

import Link from "next/link";
import { useEffect, useState, type FormEvent } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { AccountExport } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { PotatoMark } from "@/components/brand/potato-mark";
import { EmailVerificationBanner } from "@/components/app/email-verification-banner";
import {
  buttonSecondaryClass,
  FormError,
  TextField,
} from "@/components/ui/form";

export default function AccountPage() {
  const me = useMe();
  const [exporting, setExporting] = useState(false);
  const [exportError, setExportError] = useState<string | null>(null);
  const [password, setPassword] = useState("");
  const [confirmText, setConfirmText] = useState("");
  const [deleteError, setDeleteError] = useState<string | null>(null);
  const [deleting, setDeleting] = useState(false);

  useEffect(() => {
    if (me.error instanceof ApiError && me.error.status === 401) {
      window.location.assign("/login?next=%2Faccount");
    }
  }, [me.error]);

  if (me.isPending) {
    return (
      <div className="flex min-h-dvh items-center justify-center text-sm text-ink-muted">
        正在加载账号…
      </div>
    );
  }

  if (!me.data) {
    return (
      <div className="flex min-h-dvh items-center justify-center text-sm text-ink-muted">
        正在前往登录…
      </div>
    );
  }

  const user = me.data.user;
  const firstWorkspace = me.data.memberships[0];

  async function exportData() {
    setExporting(true);
    setExportError(null);
    try {
      const data = await apiFetch<AccountExport>("/api/account/export");
      const blob = new Blob([JSON.stringify(data, null, 2)], {
        type: "application/json",
      });
      const url = URL.createObjectURL(blob);
      const anchor = document.createElement("a");
      anchor.href = url;
      anchor.download = `hot-potato-export-${new Date().toISOString().slice(0, 10)}.json`;
      anchor.click();
      URL.revokeObjectURL(url);
    } catch (err) {
      setExportError(
        err instanceof ApiError ? err.message : "导出失败，请稍后重试。",
      );
    }
    setExporting(false);
  }

  async function deleteAccount(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (confirmText !== "删除") return;
    setDeleting(true);
    setDeleteError(null);
    try {
      await apiFetch<{ ok: boolean }>("/api/account/delete", {
        method: "POST",
        body: { password },
      });
      window.location.assign("/login");
    } catch (err) {
      setDeleteError(
        err instanceof ApiError ? err.message : "删除失败，请稍后重试。",
      );
      setDeleting(false);
    }
  }

  return (
    <div className="min-h-dvh">
      <header className="border-b border-line bg-paper-raised">
        <div className="mx-auto flex w-full max-w-3xl items-center justify-between px-5 py-4 sm:px-8">
          <Link
            href="/"
            className="flex items-center gap-2"
            aria-label="Hot Potato 首页"
          >
            <PotatoMark className="h-7 w-7" />
            <span className="font-display text-lg font-semibold">
              Hot Potato
            </span>
          </Link>
          <Link
            href={
              firstWorkspace ? `/w/${firstWorkspace.workspace_slug}` : "/w/new"
            }
            className="text-sm font-medium text-ink-muted underline decoration-line underline-offset-4 hover:text-ink"
          >
            {firstWorkspace ? "返回工作区" : "创建工作区"}
          </Link>
        </div>
      </header>

      <main className="mx-auto w-full max-w-3xl px-5 py-8 sm:px-8">
        <p className="font-mono text-[11px] uppercase tracking-[0.16em] text-potato">
          账号
        </p>
        <h1 className="mt-2 font-display text-3xl font-semibold tracking-tight">
          你的账号和数据。
        </h1>
        <p className="mt-2 max-w-2xl leading-relaxed text-ink-muted">
          这里可以重新发送验证邮件、导出你的数据，或者删除账号。
        </p>

        <div className="mt-8">
          <EmailVerificationBanner user={user} />
        </div>

        <section className="rounded-lg border border-line bg-paper-raised p-5">
          <h2 className="font-display text-lg font-semibold">资料</h2>
          <dl className="mt-4 space-y-3 text-sm">
            <div className="flex items-center justify-between gap-4">
              <dt className="text-ink-muted">显示名称</dt>
              <dd className="font-medium">{user.display_name}</dd>
            </div>
            <div className="flex items-center justify-between gap-4">
              <dt className="text-ink-muted">邮箱</dt>
              <dd className="font-mono text-xs">{user.email}</dd>
            </div>
            <div className="flex items-center justify-between gap-4">
              <dt className="text-ink-muted">邮箱状态</dt>
              <dd className="font-medium">
                {user.email_verified ? "已验证" : "未验证"}
              </dd>
            </div>
          </dl>
        </section>

        <section className="mt-6 rounded-lg border border-line bg-paper-raised p-5">
          <h2 className="font-display text-lg font-semibold">导出数据</h2>
          <p className="mt-2 text-sm leading-relaxed text-ink-muted">
            下载 JSON：账号资料、所属工作区、你创建的 Issue 和交接记录。
          </p>
          {exportError ? <FormError>{exportError}</FormError> : null}
          <button
            type="button"
            onClick={exportData}
            disabled={exporting}
            className={`${buttonSecondaryClass} mt-4`}
          >
            {exporting ? "正在准备…" : "下载我的数据"}
          </button>
        </section>

        <section className="mt-6 rounded-lg border border-ember/40 bg-ember/5 p-5">
          <h2 className="font-display text-lg font-semibold">删除账号</h2>
          <p className="mt-2 text-sm leading-relaxed text-ink-muted">
            删除后所有登录立即失效。你独占的工作区会被删除；有其他成员的工作区会转交给其中一位成员。此操作不可撤销。
          </p>
          <form className="mt-4 space-y-4" onSubmit={deleteAccount}>
            <TextField
              id="delete-password"
              name="password"
              type="password"
              label="当前密码"
              autoComplete="current-password"
              value={password}
              onChange={(event) => setPassword(event.target.value)}
              required
            />
            <TextField
              id="delete-confirm"
              name="confirm"
              label="输入「删除」确认"
              value={confirmText}
              onChange={(event) => setConfirmText(event.target.value)}
              hint="必须手动输入这两个字。"
              required
            />
            {deleteError ? <FormError>{deleteError}</FormError> : null}
            <button
              type="submit"
              disabled={deleting || confirmText !== "删除" || password === ""}
              className="inline-flex items-center justify-center rounded-md border border-danger bg-paper-raised px-4 py-2.5 font-medium text-danger hover:bg-ember/10 disabled:cursor-not-allowed disabled:opacity-50"
            >
              {deleting ? "正在删除…" : "永久删除账号"}
            </button>
          </form>
        </section>
      </main>
    </div>
  );
}
