"use client";

import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import { useMe } from "@/lib/auth/use-me";
import { roleLabel } from "@/lib/issues";
import {
  buttonDangerClass,
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
  inputClass,
} from "@/components/ui/form";
import {
  Card,
  CardHead,
  PageHeader,
  PermissionNotice,
} from "@/components/ui/platform";

export default function SettingsPage() {
  const params = useParams<{ workspace: string }>();
  const slug = params.workspace;
  const me = useMe();
  const membership = me.data?.memberships.find(
    (item) => item.workspace_slug === slug,
  );
  const isViewer = membership?.role === "viewer";
  const canManage =
    membership?.role === "owner" || membership?.role === "admin";

  if (!membership) {
    return (
      <div>
        <PageHeader title="工作区设置。" />
        <PermissionNotice>正在读取工作区信息。</PermissionNotice>
      </div>
    );
  }

  return (
    <SettingsForm
      key={`${membership.workspace_name}-${membership.role}`}
      slug={slug}
      initialName={membership.workspace_name}
      role={membership.role}
      canManage={canManage}
      isViewer={isViewer}
    />
  );
}

function SettingsForm({
  slug,
  initialName,
  role,
  canManage,
  isViewer,
}: {
  slug: string;
  initialName: string;
  role: string;
  canManage: boolean;
  isViewer: boolean;
}) {
  const router = useRouter();
  const queryClient = useQueryClient();
  const [name, setName] = useState(initialName);
  const [saved, setSaved] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [confirmSlug, setConfirmSlug] = useState("");
  const [deleting, setDeleting] = useState(false);

  async function save() {
    setSaving(true);
    setError(null);
    setSaved(false);
    try {
      await apiFetch(`/api/workspaces/${encodeURIComponent(slug)}`, {
        method: "PATCH",
        body: { name },
      });
      await queryClient.invalidateQueries({ queryKey: ["me"] });
      setSaved(true);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "保存失败，请重试。");
    } finally {
      setSaving(false);
    }
  }

  async function remove() {
    if (confirmSlug !== slug) return;
    setDeleting(true);
    setError(null);
    try {
      await apiFetch(`/api/workspaces/${encodeURIComponent(slug)}`, {
        method: "DELETE",
        body: { confirm_slug: confirmSlug },
      });
      await queryClient.invalidateQueries({ queryKey: ["me"] });
      router.push("/account");
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "删除失败，请重试。");
      setDeleting(false);
    }
  }

  return (
    <div className="hp-rise">
      <PageHeader
        title="工作区设置。"
        subtitle="名称、入口和危险操作；修改立即对所有成员生效。"
      />

      {isViewer ? (
        <PermissionNotice>
          你是观察者，设置对你只读。修改名称或删除工作区需要所有者或管理员权限。
        </PermissionNotice>
      ) : null}
      {saved ? (
        <div className="mt-5 rounded-[12px] bg-success-soft px-4 py-3 text-sm text-leaf">
          <strong>已保存。</strong> 新名称已经应用到这个工作区。
        </div>
      ) : null}
      {error ? <FormError>{error}</FormError> : null}

      <div className="mt-5 grid gap-4 lg:grid-cols-[minmax(0,1fr)_330px]">
        <Card>
          <CardHead title="基本信息" meta="WORKSPACE" />
          <div className="mt-4 grid gap-4 sm:grid-cols-2">
            <label className="block text-[13px] font-semibold">
              工作区名称
              <input
                value={name}
                onChange={(event) => setName(event.target.value)}
                readOnly={!canManage}
                className={inputClass}
              />
            </label>
            <label className="block text-[13px] font-semibold">
              URL 标识
              <input value={slug} readOnly className={inputClass} />
            </label>
            <label className="block text-[13px] font-semibold">
              你的角色
              <input value={roleLabel(role)} readOnly className={inputClass} />
            </label>
          </div>
          {canManage ? (
            <div className="mt-4 flex flex-wrap gap-2.5">
              <button
                type="button"
                onClick={save}
                disabled={saving || name.trim() === ""}
                className={buttonPrimaryClass}
              >
                {saving ? "保存中…" : "保存"}
              </button>
              <button
                type="button"
                onClick={() => setName(initialName)}
                className={buttonSecondaryClass}
              >
                重置
              </button>
            </div>
          ) : null}
        </Card>

        <aside className="flex flex-col gap-4">
          <Card>
            <CardHead title="入口" />
            <div className="mt-2">
              <Link
                href={`/w/${slug}/members`}
                className="flex items-center justify-between gap-3 border-b border-line py-2.5 text-[13px] hover:text-ember-strong"
              >
                <span className="text-ink-muted">成员与邀请</span>
                <span>查看 →</span>
              </Link>
              <Link
                href={`/w/${slug}/settings/vcs`}
                className="flex items-center justify-between gap-3 border-b border-line py-2.5 text-[13px] hover:text-ember-strong"
              >
                <span className="text-ink-muted">GitHub</span>
                <span>查看 →</span>
              </Link>
              <Link
                href={`/w/${slug}/settings/storage`}
                className="flex items-center justify-between gap-3 border-b border-line py-2.5 text-[13px] hover:text-ember-strong"
              >
                <span className="text-ink-muted">存储</span>
                <span>查看 →</span>
              </Link>
              <Link
                href={`/w/${slug}/integrations`}
                className="flex items-center justify-between gap-3 border-b border-line py-2.5 text-[13px] hover:text-ember-strong"
              >
                <span className="text-ink-muted">出站通知</span>
                <span>查看 →</span>
              </Link>
              <Link
                href={`/w/${slug}/runtimes`}
                className="flex items-center justify-between gap-3 py-2.5 text-[13px] hover:text-ember-strong"
              >
                <span className="text-ink-muted">运行时</span>
                <span>查看 →</span>
              </Link>
            </div>
          </Card>

          <Card>
            <CardHead title="危险区域" />
            {role === "owner" ? (
              <>
                <p className="mt-2 text-[13px] leading-relaxed text-ink-muted">
                  删除工作区会让所有任务、运行、产物与仓库映射不可恢复。请输入工作区标识
                  <code className="mx-1 rounded bg-paper-deep px-1.5 py-0.5 font-mono text-[12px]">
                    {slug}
                  </code>
                  确认。
                </p>
                <input
                  value={confirmSlug}
                  onChange={(event) => setConfirmSlug(event.target.value)}
                  placeholder={slug}
                  className={inputClass}
                  aria-label="输入工作区标识确认删除"
                />
                <button
                  type="button"
                  onClick={remove}
                  disabled={confirmSlug !== slug || deleting}
                  className={`${buttonDangerClass} mt-3`}
                >
                  {deleting ? "正在删除…" : "永久删除工作区"}
                </button>
                <p className="mt-2 text-[12px] text-ink-muted">
                  想保留任务和历史？先不要删除，等自动备份能力接入后再处理。
                </p>
              </>
            ) : (
              <p className="mt-2 text-[13px] leading-relaxed text-ink-muted">
                只有工作区所有者可以删除工作区。你可以联系所有者，或先转移所有权。
              </p>
            )}
          </Card>
        </aside>
      </div>
    </div>
  );
}
