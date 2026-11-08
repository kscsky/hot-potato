"use client";

import Link from "next/link";
import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { Organization } from "@/lib/api/types";
import { usePublicConfig } from "@/lib/api/use-public-config";
import { useMe } from "@/lib/auth/use-me";
import { useOrganizations } from "@/lib/hooks/platform-v2";
import { formatDateTime } from "@/lib/issues";
import { PotatoMark } from "@/components/brand/potato-mark";
import {
  buttonGhostClass,
  buttonPrimaryClass,
  FormError,
  inputClass,
} from "@/components/ui/form";
import {
  Card,
  EmptyState,
  ErrorState,
  LoadingBlock,
  PageHeader,
  Pill,
} from "@/components/ui/platform";

export default function OrganizationsPage() {
  const publicConfig = usePublicConfig();
  const me = useMe();
  const saasEnabled = publicConfig.data?.features.saas ?? false;
  const organizations = useOrganizations(saasEnabled);
  const queryClient = useQueryClient();
  const [createOpen, setCreateOpen] = useState(false);
  const [name, setName] = useState("");
  const [slug, setSlug] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function create() {
    setBusy(true);
    setError(null);
    try {
      await apiFetch<Organization>("/api/orgs", {
        method: "POST",
        body: { name, slug },
      });
      setName("");
      setSlug("");
      setCreateOpen(false);
      await queryClient.invalidateQueries({ queryKey: ["organizations"] });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "创建失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  const workspace = me.data?.memberships[0];

  return (
    <div className="product-theme min-h-dvh bg-paper text-ink">
      <header className="border-b border-line bg-paper-raised">
        <div className="mx-auto flex w-full max-w-5xl items-center justify-between gap-3 px-5 py-4 sm:px-8">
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
          <div className="flex items-center gap-4 text-sm">
            {workspace ? (
              <Link
                href={`/w/${workspace.workspace_slug}`}
                className="text-ink-muted hover:text-ink"
              >
                返回工作区
              </Link>
            ) : null}
            <Link href="/account" className="text-ink-muted hover:text-ink">
              账号
            </Link>
          </div>
        </div>
      </header>

      <main className="hp-rise mx-auto w-full max-w-5xl px-5 py-8 sm:px-8">
        <PageHeader
          title="组织。"
          subtitle="把多个工作区、企业 SSO 和账单收在一个组织下；自部署默认不启用 SaaS。"
          actions={
            saasEnabled ? (
              <button
                type="button"
                className={buttonPrimaryClass}
                onClick={() => {
                  setCreateOpen(true);
                  setError(null);
                }}
              >
                创建组织
              </button>
            ) : null
          }
        />

        {!saasEnabled ? (
          <div className="mt-5 rounded-[14px] bg-paper-raised p-5 text-sm leading-relaxed text-ink-muted">
            这个部署没有启用
            SaaS（HP_SAAS=false）。工作区可以照常使用；组织、企业 SSO
            和订阅需要服务端显式开启。
          </div>
        ) : null}
        {error ? <FormError>{error}</FormError> : null}

        {createOpen ? (
          <Card className="mt-5 max-w-[640px]">
            <div className="mt-0 grid gap-4">
              <label className="block text-[13px] font-semibold">
                名称
                <input
                  value={name}
                  onChange={(event) => setName(event.target.value)}
                  className={inputClass}
                />
              </label>
              <label className="block text-[13px] font-semibold">
                URL 标识
                <input
                  value={slug}
                  onChange={(event) => setSlug(event.target.value)}
                  placeholder="例如：acme"
                  className={inputClass}
                />
                <span className="mt-1 block text-[12px] font-normal text-ink-muted">
                  留空会根据名称自动生成；只能用小写字母、数字和连字符。
                </span>
              </label>
            </div>
            <div className="mt-4 flex gap-2.5">
              <button
                type="button"
                onClick={create}
                disabled={busy || !name.trim()}
                className={buttonPrimaryClass}
              >
                {busy ? "创建中…" : "创建组织"}
              </button>
              <button
                type="button"
                onClick={() => setCreateOpen(false)}
                className={buttonGhostClass}
              >
                取消
              </button>
            </div>
          </Card>
        ) : null}

        <div className="mt-6">
          {!saasEnabled ? null : organizations.isPending ? (
            <LoadingBlock rows={3} />
          ) : organizations.isError ? (
            <ErrorState
              error={organizations.error}
              onRetry={() => organizations.refetch()}
            />
          ) : (organizations.data?.organizations ?? []).length === 0 ? (
            <EmptyState
              icon="◇"
              title="还没有组织。"
              copy="组织用于把多个工作区归到同一张企业账单下。个人项目可以留在工作区层。"
              action={
                <button
                  type="button"
                  className={buttonPrimaryClass}
                  onClick={() => setCreateOpen(true)}
                >
                  创建第一个组织
                </button>
              }
            />
          ) : (
            <ul className="grid gap-4 md:grid-cols-2">
              {organizations.data?.organizations.map((org) => (
                <li key={org.id} className="rounded-[18px] bg-paper-raised p-5">
                  <div className="flex items-start justify-between gap-3">
                    <div className="min-w-0">
                      <Link
                        href={`/orgs/${org.id}`}
                        className="block truncate text-lg font-semibold hover:text-ember-strong"
                      >
                        {org.name}
                      </Link>
                      <p className="mt-1 text-[12px] text-ink-muted">
                        /o/{org.slug} · 创建于 {formatDateTime(org.created_at)}
                      </p>
                    </div>
                    <Pill tone="ok">活跃</Pill>
                  </div>
                  <div className="mt-4 flex flex-wrap gap-2">
                    <Link
                      href={`/orgs/${org.id}`}
                      className="text-[13px] font-semibold text-ember-strong"
                    >
                      打开 →
                    </Link>
                    <Link
                      href={`/orgs/${org.id}/sso`}
                      className="text-[13px] text-ink-muted hover:text-ink"
                    >
                      SSO
                    </Link>
                    <Link
                      href={`/orgs/${org.id}/billing`}
                      className="text-[13px] text-ink-muted hover:text-ink"
                    >
                      用量与账单
                    </Link>
                  </div>
                </li>
              ))}
            </ul>
          )}
        </div>
      </main>
    </div>
  );
}
