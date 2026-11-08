"use client";

import { useParams } from "next/navigation";
import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { OrgDomain } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import {
  useOrganization,
  useOrganizationDomains,
  useOrganizationMembers,
  useOrganizationSSO,
} from "@/lib/hooks/platform-v2";
import { formatDateTime } from "@/lib/issues";
import { OrgShell } from "@/components/org/org-shell";
import {
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
  inputClass,
} from "@/components/ui/form";
import {
  Card,
  CardHead,
  CopyButton,
  ErrorState,
  LoadingBlock,
  PageHeader,
  Pill,
} from "@/components/ui/platform";

export default function OrganizationSSOPage() {
  const params = useParams<{ org: string }>();
  const orgKey = params.org;
  const me = useMe();
  const org = useOrganization(orgKey);
  const members = useOrganizationMembers(orgKey);
  const sso = useOrganizationSSO(orgKey);
  const domains = useOrganizationDomains(orgKey);

  const currentMember = (members.data?.members ?? []).find(
    (member) => member.user_id === me.data?.user.id,
  );
  const role = currentMember?.role;
  const isOwner = role === "owner";
  const orgName = org.data?.name ?? "组织";

  if (
    org.isPending ||
    members.isPending ||
    sso.isPending ||
    domains.isPending
  ) {
    return (
      <OrgShell org={orgKey} orgName={orgName} role={role}>
        <LoadingBlock rows={3} label="正在加载 SSO 配置…" />
      </OrgShell>
    );
  }
  if (org.isError) {
    return (
      <OrgShell org={orgKey} orgName={orgName} role={role}>
        <ErrorState error={org.error} onRetry={() => org.refetch()} />
      </OrgShell>
    );
  }

  return (
    <OrgShell org={orgKey} orgName={orgName} role={role}>
      <PageHeader
        title="单点登录。"
        subtitle="用企业身份提供商（OIDC）登录；域名验证通过后才能启用，强制 SSO 也会保留所有者作为 break-glass。"
        actions={
          <Pill tone={sso.data?.enabled ? "ok" : "muted"}>
            {sso.data?.enabled ? "已启用 · OIDC" : "未启用"}
          </Pill>
        }
      />
      {!isOwner ? (
        <div className="mt-5 rounded-[12px] bg-paper-deep px-4 py-3 text-sm text-ink-muted">
          只有组织所有者可以修改 SSO。你可以查看配置摘要和域名状态。
        </div>
      ) : null}

      <div className="mt-5 grid gap-4 lg:grid-cols-[minmax(0,1fr)_340px]">
        <div className="space-y-4">
          <SSOForm orgKey={orgKey} canEdit={isOwner} />
          <DomainsCard
            orgKey={orgKey}
            domains={domains.data?.domains ?? []}
            canEdit={isOwner}
          />
        </div>
        <aside className="space-y-4">
          <Card>
            <CardHead title="上线前检查" />
            <ul className="mt-3 space-y-2 text-[13px] text-ink-muted">
              <li>
                · IdP 回调地址：
                <code className="break-all font-mono text-[11px]">
                  /api/auth/sso/callback
                </code>
              </li>
              <li>· 至少一个组织域名已验证</li>
              <li>· 强制 SSO 前确认所有者可以密码登录</li>
              <li>· 成员邮箱域名必须属于组织</li>
            </ul>
          </Card>
          <Card>
            <CardHead title="登录流程" />
            <p className="mt-2 text-[13px] leading-relaxed text-ink-muted">
              成员在登录页输入邮箱，系统找到对应组织后跳转
              IdP。首次登录会自动加入组织，默认角色是成员。
            </p>
          </Card>
        </aside>
      </div>
    </OrgShell>
  );
}

function SSOForm({ orgKey, canEdit }: { orgKey: string; canEdit: boolean }) {
  const sso = useOrganizationSSO(orgKey);
  return (
    <SSOFormInner
      key={`${sso.data?.issuer}-${sso.data?.client_id}-${sso.data?.enabled}`}
      orgKey={orgKey}
      canEdit={canEdit}
      initial={{
        issuer: sso.data?.issuer ?? "",
        clientId: sso.data?.client_id ?? "",
        enabled: sso.data?.enabled ?? false,
        enforce: sso.data?.enforce ?? false,
        hasSecret: sso.data?.has_secret ?? false,
      }}
    />
  );
}

function SSOFormInner({
  orgKey,
  canEdit,
  initial,
}: {
  orgKey: string;
  canEdit: boolean;
  initial: {
    issuer: string;
    clientId: string;
    enabled: boolean;
    enforce: boolean;
    hasSecret: boolean;
  };
}) {
  const queryClient = useQueryClient();
  const [issuer, setIssuer] = useState(initial.issuer);
  const [clientId, setClientId] = useState(initial.clientId);
  const [clientSecret, setClientSecret] = useState("");
  const [enabled, setEnabled] = useState(initial.enabled);
  const [enforce, setEnforce] = useState(initial.enforce);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function save() {
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      await apiFetch(`/api/orgs/${encodeURIComponent(orgKey)}/sso/oidc`, {
        method: "PUT",
        body: {
          issuer,
          client_id: clientId,
          client_secret: clientSecret || undefined,
          enabled,
          enforce,
        },
      });
      setClientSecret("");
      setNotice("SSO 配置已保存。");
      await queryClient.invalidateQueries({
        queryKey: ["organization-sso", orgKey],
      });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "保存失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  async function disable() {
    if (!window.confirm("停用 SSO？成员将回到密码登录。")) return;
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      await apiFetch(`/api/orgs/${encodeURIComponent(orgKey)}/sso/oidc`, {
        method: "DELETE",
      });
      await queryClient.invalidateQueries({
        queryKey: ["organization-sso", orgKey],
      });
      setNotice("SSO 配置已删除。");
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "停用失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  return (
    <Card>
      <CardHead title="OIDC 配置" meta="SSO" />
      {notice ? (
        <div className="mt-3 rounded-[10px] bg-success-soft px-3 py-2.5 text-sm text-leaf">
          {notice}
        </div>
      ) : null}
      {error ? <FormError>{error}</FormError> : null}
      <div className="mt-4 grid gap-4 sm:grid-cols-2">
        <label className="block text-[13px] font-semibold sm:col-span-2">
          Issuer
          <input
            value={issuer}
            onChange={(event) => setIssuer(event.target.value)}
            readOnly={!canEdit}
            placeholder="https://idp.example.com"
            className={inputClass}
          />
          <span className="mt-1 block text-[12px] font-normal text-ink-muted">
            必须支持 `/.well-known/openid-configuration`。
          </span>
        </label>
        <label className="block text-[13px] font-semibold">
          Client ID
          <input
            value={clientId}
            onChange={(event) => setClientId(event.target.value)}
            readOnly={!canEdit}
            className={inputClass}
          />
        </label>
        <label className="block text-[13px] font-semibold">
          Client Secret
          <input
            type="password"
            value={clientSecret}
            onChange={(event) => setClientSecret(event.target.value)}
            readOnly={!canEdit}
            placeholder={
              initial.hasSecret ? "已保存，留空不修改" : "填写 client secret"
            }
            className={inputClass}
          />
        </label>
        <label className="flex items-start gap-2 rounded-[10px] bg-paper p-3 text-[13px] sm:col-span-2">
          <input
            type="checkbox"
            checked={enabled}
            onChange={(event) => setEnabled(event.target.checked)}
            disabled={!canEdit}
            className="mt-0.5"
          />
          <span>
            <strong>启用 SSO</strong>
            <span className="mt-0.5 block text-[12px] text-ink-muted">
              启用前至少需要一个已验证域名。
            </span>
          </span>
        </label>
        <label className="flex items-start gap-2 rounded-[10px] bg-paper p-3 text-[13px] sm:col-span-2">
          <input
            type="checkbox"
            checked={enforce}
            onChange={(event) => setEnforce(event.target.checked)}
            disabled={!canEdit}
            className="mt-0.5"
          />
          <span>
            <strong>强制 SSO</strong>
            <span className="mt-0.5 block text-[12px] text-ink-muted">
              组织成员必须走企业登录；所有者仍保留密码登录作为 break-glass。
            </span>
          </span>
        </label>
      </div>
      {canEdit ? (
        <div className="mt-4 flex flex-wrap gap-2.5">
          <button
            type="button"
            onClick={save}
            disabled={busy || !issuer.trim() || !clientId.trim()}
            className={buttonPrimaryClass}
          >
            {busy ? "保存中…" : "保存配置"}
          </button>
          {initial.hasSecret ? (
            <button
              type="button"
              onClick={disable}
              disabled={busy}
              className={buttonSecondaryClass}
            >
              停用 SSO
            </button>
          ) : null}
        </div>
      ) : null}
    </Card>
  );
}

function DomainsCard({
  orgKey,
  domains,
  canEdit,
}: {
  orgKey: string;
  domains: OrgDomain[];
  canEdit: boolean;
}) {
  const queryClient = useQueryClient();
  const [domain, setDomain] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function add() {
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      await apiFetch(`/api/orgs/${encodeURIComponent(orgKey)}/domains`, {
        method: "POST",
        body: { domain },
      });
      setDomain("");
      setNotice("域名已添加。请把 TXT 记录加到 DNS 后再验证。");
      await queryClient.invalidateQueries({
        queryKey: ["organization-domains", orgKey],
      });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "添加失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  async function verify(item: OrgDomain) {
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      await apiFetch(
        `/api/orgs/${encodeURIComponent(orgKey)}/domains/${encodeURIComponent(item.id)}/verify`,
        { method: "POST" },
      );
      setNotice("域名已验证。");
      await queryClient.invalidateQueries({
        queryKey: ["organization-domains", orgKey],
      });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "DNS 记录还没有生效。");
    } finally {
      setBusy(false);
    }
  }

  async function remove(item: OrgDomain) {
    if (!window.confirm(`删除域名 ${item.domain}？`)) return;
    setBusy(true);
    setError(null);
    try {
      await apiFetch(
        `/api/orgs/${encodeURIComponent(orgKey)}/domains/${encodeURIComponent(item.id)}`,
        { method: "DELETE" },
      );
      await queryClient.invalidateQueries({
        queryKey: ["organization-domains", orgKey],
      });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "删除失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  return (
    <Card>
      <CardHead title="允许的邮箱域" meta="DOMAINS" />
      {notice ? (
        <div className="mt-3 rounded-[10px] bg-success-soft px-3 py-2.5 text-sm text-leaf">
          {notice}
        </div>
      ) : null}
      {error ? <FormError>{error}</FormError> : null}
      <div className="mt-3 space-y-2">
        {domains.map((item) => (
          <div key={item.id} className="rounded-[12px] bg-paper p-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <strong className="text-[13px]">{item.domain}</strong>
              <Pill tone={item.verified_at ? "ok" : "warn"}>
                {item.verified_at ? "已验证" : "待验证"}
              </Pill>
            </div>
            <p className="mt-1 text-[11px] text-ink-muted">
              添加于 {formatDateTime(item.created_at)}
            </p>
            {!item.verified_at ? (
              <div className="mt-2 flex flex-wrap items-center gap-2 rounded-[8px] bg-paper-raised px-2.5 py-2">
                <code className="min-w-0 flex-1 break-all font-mono text-[11px]">
                  TXT {item.verify_token}
                </code>
                <CopyButton value={item.verify_token} />
              </div>
            ) : null}
            {canEdit ? (
              <div className="mt-2 flex gap-3 text-[12px]">
                {!item.verified_at ? (
                  <button
                    type="button"
                    onClick={() => verify(item)}
                    disabled={busy}
                    className="font-semibold text-ember-strong disabled:opacity-50"
                  >
                    验证
                  </button>
                ) : null}
                <button
                  type="button"
                  onClick={() => remove(item)}
                  disabled={busy}
                  className="font-semibold text-danger disabled:opacity-50"
                >
                  删除
                </button>
              </div>
            ) : null}
          </div>
        ))}
        {domains.length === 0 ? (
          <p className="text-[13px] text-ink-muted">还没有添加域名。</p>
        ) : null}
      </div>
      {canEdit ? (
        <div className="mt-3 flex flex-wrap gap-2 border-t border-line pt-3">
          <input
            value={domain}
            onChange={(event) => setDomain(event.target.value)}
            placeholder="example.com"
            className={`${inputClass} mt-0 min-w-[220px] flex-1`}
          />
          <button
            type="button"
            onClick={add}
            disabled={busy || !domain.trim()}
            className={buttonPrimaryClass}
          >
            添加域名
          </button>
        </div>
      ) : null}
      <p className="mt-3 text-[12px] leading-relaxed text-ink-muted">
        验证失败通常是 DNS 尚未传播；把 TXT
        记录值原样加入域名根。未验证域名不能启用 SSO。
      </p>
    </Card>
  );
}
