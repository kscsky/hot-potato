"use client";

import Link from "next/link";
import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { CreatePersonalTokenResponse } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { usePersonalTokens } from "@/lib/hooks/platform-v2";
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
  CardHead,
  EmptyState,
  ErrorState,
  LoadingBlock,
  PageHeader,
  SecretOnce,
} from "@/components/ui/platform";

const scopeOptions = [
  {
    value: "workspace:read",
    label: "读取工作区",
    hint: "任务、成员、运行时和产物列表",
  },
  { value: "issue:read", label: "读取任务", hint: "任务详情、路线和评论" },
  { value: "issue:write", label: "写入任务", hint: "创建任务、评论和交棒" },
  { value: "run:trigger", label: "触发运行", hint: "触发端点和取消调用" },
  { value: "chat:write", label: "发送 Chat", hint: "创建会话和消息" },
  { value: "admin", label: "全部权限", hint: "包含管理操作，请谨慎授予" },
];

export default function PersonalTokensPage() {
  const me = useMe();
  const tokens = usePersonalTokens();
  const queryClient = useQueryClient();
  const [createOpen, setCreateOpen] = useState(false);
  const [name, setName] = useState("");
  const [scopes, setScopes] = useState<string[]>([
    "workspace:read",
    "issue:read",
    "issue:write",
  ]);
  const [expires, setExpires] = useState(90);
  const [created, setCreated] = useState<CreatePersonalTokenResponse | null>(
    null,
  );
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const workspace = me.data?.memberships[0];

  async function create() {
    setBusy(true);
    setError(null);
    try {
      const response = await apiFetch<CreatePersonalTokenResponse>(
        "/api/me/tokens",
        {
          method: "POST",
          body: { name, scopes, expires_in_days: expires },
        },
      );
      setCreated(response);
      setCreateOpen(false);
      setName("");
      await queryClient.invalidateQueries({ queryKey: ["personal-tokens"] });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "创建失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  async function revoke(id: string) {
    if (!window.confirm("撤销这个 token？使用它的脚本会立即失败。")) return;
    setBusy(true);
    setError(null);
    try {
      await apiFetch(`/api/me/tokens/${encodeURIComponent(id)}`, {
        method: "DELETE",
      });
      await queryClient.invalidateQueries({ queryKey: ["personal-tokens"] });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "撤销失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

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
          <Link
            href={workspace ? `/w/${workspace.workspace_slug}` : "/account"}
            className="text-sm font-medium text-ink-muted underline decoration-line underline-offset-4 hover:text-ink"
          >
            {workspace ? "返回工作区" : "账号设置"}
          </Link>
        </div>
      </header>

      <main className="hp-rise mx-auto w-full max-w-5xl px-5 py-8 sm:px-8">
        <PageHeader
          title="个人访问令牌。"
          subtitle="给 CLI 或脚本使用，不走浏览器 cookie；token 只在创建时展示一次。"
          actions={
            <button
              type="button"
              onClick={() => {
                setCreateOpen(true);
                setError(null);
                setCreated(null);
              }}
              className={buttonPrimaryClass}
            >
              新建令牌
            </button>
          }
        />

        {error ? <FormError>{error}</FormError> : null}
        {created ? (
          <Card className="mt-5 max-w-[760px]">
            <CardHead title="令牌已创建" meta="ONE-TIME TOKEN" />
            <div className="mt-4">
              <SecretOnce
                token={created.token}
                copy="复制后放进本机配置；服务端只保存哈希，丢失只能重建。"
                onDone={() => setCreated(null)}
              />
            </div>
          </Card>
        ) : null}

        {createOpen ? (
          <Card className="mt-5 max-w-[820px]">
            <CardHead title="新建令牌" meta="PAT" />
            <div className="mt-4 grid gap-4 sm:grid-cols-2">
              <label className="block text-[13px] font-semibold">
                名称
                <input
                  value={name}
                  onChange={(event) => setName(event.target.value)}
                  placeholder="例如：发布脚本"
                  className={inputClass}
                />
              </label>
              <label className="block text-[13px] font-semibold">
                有效期
                <select
                  value={expires}
                  onChange={(event) => setExpires(Number(event.target.value))}
                  className={inputClass}
                >
                  <option value={30}>30 天</option>
                  <option value={90}>90 天</option>
                  <option value={365}>365 天</option>
                  <option value={0}>永不过期</option>
                </select>
                {expires === 0 ? (
                  <span className="mt-1 block text-[12px] font-normal text-danger">
                    永不过期的 token 泄露后无法自动失效，请谨慎。
                  </span>
                ) : null}
              </label>
              <div className="sm:col-span-2">
                <p className="text-[13px] font-semibold">权限</p>
                <div className="mt-2 grid gap-2 sm:grid-cols-2">
                  {scopeOptions.map((option) => {
                    const checked = scopes.includes(option.value);
                    return (
                      <label
                        key={option.value}
                        className={`flex cursor-pointer items-start gap-2.5 rounded-[10px] border px-3 py-2.5 text-[13px] ${
                          checked
                            ? "border-ember bg-teal-soft"
                            : "border-line bg-paper"
                        }`}
                      >
                        <input
                          type="checkbox"
                          checked={checked}
                          onChange={() =>
                            setScopes(
                              checked
                                ? scopes.filter(
                                    (scope) => scope !== option.value,
                                  )
                                : [...scopes, option.value],
                            )
                          }
                        />
                        <span>
                          <strong>{option.label}</strong>
                          <span className="mt-0.5 block text-[11px] text-ink-muted">
                            {option.hint}
                          </span>
                        </span>
                      </label>
                    );
                  })}
                </div>
              </div>
            </div>
            <div className="mt-4 flex gap-2.5">
              <button
                type="button"
                onClick={create}
                disabled={busy || !name.trim() || scopes.length === 0}
                className={buttonPrimaryClass}
              >
                {busy ? "创建中…" : "创建令牌"}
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
          {tokens.isPending ? (
            <LoadingBlock rows={3} />
          ) : tokens.isError ? (
            <ErrorState error={tokens.error} onRetry={() => tokens.refetch()} />
          ) : (tokens.data?.tokens ?? []).length === 0 ? (
            <EmptyState
              icon="⌘"
              title="还没有个人令牌。"
              copy="CLI、脚本或自动化需要一个 Bearer token 时，在这里创建。"
              action={
                <button
                  type="button"
                  className={buttonPrimaryClass}
                  onClick={() => setCreateOpen(true)}
                >
                  新建第一个令牌
                </button>
              }
            />
          ) : (
            <div className="overflow-hidden rounded-[18px] bg-paper-raised">
              <div className="flex items-center justify-between px-5 pb-2 pt-[18px]">
                <h2 className="text-base font-semibold">令牌</h2>
                <span className="text-[13px] text-ink-muted">
                  {tokens.data?.tokens.length} 个
                </span>
              </div>
              <ul className="divide-y divide-line px-2">
                {tokens.data?.tokens.map((token) => {
                  return (
                    <li
                      key={token.id}
                      className="flex flex-wrap items-center gap-3 rounded-[10px] px-3 py-3.5 hover:bg-paper"
                    >
                      <div className="min-w-0 flex-1">
                        <div className="flex flex-wrap items-center gap-2">
                          <strong className="text-[14px]">{token.name}</strong>
                        </div>
                        <p className="mt-1 font-mono text-[12px] text-ink-muted">
                          {token.token_prefix}
                        </p>
                        <p className="mt-1 text-[12px] text-ink-muted">
                          {token.scopes.join(" · ")}
                          {" · "}
                          {token.last_used_at
                            ? `最近使用 ${formatDateTime(token.last_used_at)}`
                            : "还没有使用过"}
                        </p>
                      </div>
                      <div className="text-right text-[12px] text-ink-muted">
                        <p>创建于 {formatDateTime(token.created_at)}</p>
                        <p>
                          {token.expires_at
                            ? `到期 ${formatDateTime(token.expires_at)}`
                            : "永不过期"}
                        </p>
                      </div>
                      <button
                        type="button"
                        onClick={() => revoke(token.id)}
                        disabled={busy}
                        className="text-[12px] font-semibold text-danger hover:underline disabled:opacity-50"
                      >
                        撤销
                      </button>
                    </li>
                  );
                })}
              </ul>
            </div>
          )}
        </div>
      </main>
    </div>
  );
}
