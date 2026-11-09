"use client";

import Link from "next/link";
import { useEffect, useState, type FormEvent } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { AccountExport } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { EmailVerificationBanner } from "@/components/app/email-verification-banner";
import { SiteShell } from "@/components/site/site-shell";
import { Card, CardHead, PageHeader, Pill } from "@/components/ui/platform";
import {
  buttonDangerClass,
  buttonSecondaryClass,
  TextField,
} from "@/components/ui/form";

export default function AccountPage() {
  const me = useMe();
  const [exporting, setExporting] = useState(false);
  const [exportError, setExportError] = useState<string | null>(null);
  const [exportNotice, setExportNotice] = useState<string | null>(null);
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
      <SiteShell>
        <p className="py-16 text-center text-sm text-ink-muted">
          正在加载账号…
        </p>
      </SiteShell>
    );
  }

  if (!me.data) {
    return (
      <SiteShell>
        <p className="py-16 text-center text-sm text-ink-muted">
          正在前往登录…
        </p>
      </SiteShell>
    );
  }

  const user = me.data.user;
  const firstWorkspace = me.data.memberships[0];

  async function exportData() {
    setExporting(true);
    setExportError(null);
    setExportNotice(null);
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
      setExportNotice("导出已生成，浏览器开始下载。");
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
    <SiteShell
      primaryHref={
        firstWorkspace ? `/w/${firstWorkspace.workspace_slug}` : "/w/new"
      }
      primaryLabel={firstWorkspace ? "返回工作区" : "创建工作区"}
    >
      <PageHeader
        title="账号设置。"
        subtitle="资料、数据与账号生命周期；工作区身份在工作区里单独管理。"
      />

      <div className="mt-5">
        <EmailVerificationBanner user={user} />
      </div>

      <Card>
        <CardHead title="资料" meta="PROFILE" />
        <dl className="mt-3 divide-y divide-line text-sm">
          <div className="flex items-center justify-between gap-4 py-3">
            <dt className="text-ink-muted">显示名称</dt>
            <dd className="font-medium">{user.display_name}</dd>
          </div>
          <div className="flex items-center justify-between gap-4 py-3">
            <dt className="text-ink-muted">邮箱</dt>
            <dd className="flex min-w-0 items-center gap-2">
              <span className="truncate font-mono text-xs">{user.email}</span>
              <Pill tone={user.email_verified ? "ok" : "warn"}>
                {user.email_verified ? "已验证" : "未验证"}
              </Pill>
            </dd>
          </div>
        </dl>
        <div className="mt-4 flex flex-wrap gap-2">
          <Link href="/account/tokens" className={buttonSecondaryClass}>
            管理 PAT
          </Link>
        </div>
      </Card>

      <Card className="mt-4">
        <CardHead title="导出数据" meta="EXPORT" />
        <p className="mt-2 text-sm leading-relaxed text-ink-muted">
          导出你的账号资料、所属工作区、任务与交接记录的 JSON 副本。
        </p>
        {exportError ? (
          <div
            role="alert"
            className="mt-3 rounded-[10px] bg-danger-soft px-3 py-2.5 text-sm text-danger"
          >
            {exportError}
          </div>
        ) : null}
        {exportNotice ? (
          <div
            role="status"
            className="mt-3 rounded-[10px] bg-success-soft px-3 py-2.5 text-sm text-leaf"
          >
            {exportNotice}
          </div>
        ) : null}
        <button
          type="button"
          onClick={exportData}
          disabled={exporting}
          className={`${buttonSecondaryClass} mt-4`}
        >
          {exporting ? "正在准备…" : "请求导出"}
        </button>
      </Card>

      <section className="mt-4 rounded-[18px] bg-paper-raised p-5 ring-1 ring-danger/25">
        <CardHead
          title="删除账号"
          actions={<Pill tone="warn">不可撤销</Pill>}
        />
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
          {deleteError ? (
            <div
              role="alert"
              className="rounded-[10px] bg-danger-soft px-3 py-2.5 text-sm text-danger"
            >
              {deleteError}
            </div>
          ) : null}
          <button
            type="submit"
            disabled={deleting || confirmText !== "删除" || password === ""}
            className={buttonDangerClass}
          >
            {deleting ? "正在删除…" : "永久删除账号"}
          </button>
        </form>
      </section>
    </SiteShell>
  );
}
