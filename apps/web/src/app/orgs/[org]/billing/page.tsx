"use client";

import { useParams } from "next/navigation";
import { useState } from "react";
import { ApiError, apiFetch, API_BASE_URL } from "@/lib/api/client";
import { useMe } from "@/lib/auth/use-me";
import {
  useOrganization,
  useOrganizationEntitlements,
  useOrganizationMembers,
  useOrganizationSubscription,
  useOrganizationUsage,
} from "@/lib/hooks/platform-v2";
import { formatDateTime } from "@/lib/issues";
import { OrgShell } from "@/components/org/org-shell";
import {
  FormError,
  buttonPrimaryClass,
  buttonSecondaryClass,
} from "@/components/ui/form";
import {
  Card,
  CardHead,
  ErrorState,
  LoadingBlock,
  PageHeader,
  Pill,
  StatCard,
} from "@/components/ui/platform";

export default function OrganizationBillingPage() {
  const params = useParams<{ org: string }>();
  const orgKey = params.org;
  const me = useMe();
  const org = useOrganization(orgKey);
  const members = useOrganizationMembers(orgKey);
  const subscription = useOrganizationSubscription(orgKey);
  const entitlements = useOrganizationEntitlements(orgKey);
  const usage = useOrganizationUsage(orgKey);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const currentMember = (members.data?.members ?? []).find(
    (member) => member.user_id === me.data?.user.id,
  );
  const role = currentMember?.role;
  const canManageBilling = role === "owner" || role === "billing";
  const orgName = org.data?.name ?? "组织";

  async function openPortal() {
    setBusy(true);
    setError(null);
    try {
      const result = await apiFetch<{ url: string }>(
        `/api/orgs/${encodeURIComponent(orgKey)}/billing/portal`,
        { method: "POST" },
      );
      window.location.assign(result.url);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "无法打开账单门户。");
      setBusy(false);
    }
  }

  async function startCheckout(plan: "team" | "enterprise") {
    setBusy(true);
    setError(null);
    try {
      const result = await apiFetch<{ url: string }>(
        `/api/orgs/${encodeURIComponent(orgKey)}/billing/checkout`,
        { method: "POST", body: { plan } },
      );
      window.location.assign(result.url);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "无法创建结账会话。");
      setBusy(false);
    }
  }

  async function exportUsage() {
    setBusy(true);
    setError(null);
    try {
      const response = await fetch(
        `${API_BASE_URL}/api/orgs/${encodeURIComponent(orgKey)}/usage/export`,
        { credentials: "include" },
      );
      if (!response.ok) throw new Error("export failed");
      const blob = await response.blob();
      const url = URL.createObjectURL(blob);
      const anchor = document.createElement("a");
      anchor.href = url;
      anchor.download = "usage.csv";
      anchor.click();
      URL.revokeObjectURL(url);
    } catch {
      setError("用量导出失败，请稍后重试。");
    } finally {
      setBusy(false);
    }
  }

  if (org.isPending || members.isPending) {
    return (
      <OrgShell org={orgKey} orgName={orgName} role={role}>
        <LoadingBlock rows={3} label="正在加载订阅…" />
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

  const plan = subscription.data?.plan ?? "free";
  const status = subscription.data?.status ?? "active";
  const entitlementList = entitlements.data;
  const usageData = usage.data;
  const runsLimit = entitlementList?.runs_per_month ?? 100;
  const workspacesLimit = entitlementList?.workspaces ?? 1;
  const membersLimit = entitlementList?.members ?? 5;
  const runsPct =
    runsLimit === -1
      ? 0
      : Math.min(100, Math.round(((usageData?.runs ?? 0) / runsLimit) * 100));
  const workspacesPct =
    workspacesLimit === -1
      ? 0
      : Math.min(
          100,
          Math.round(((usageData?.workspaces ?? 0) / workspacesLimit) * 100),
        );
  const membersPct =
    membersLimit === -1
      ? 0
      : Math.min(
          100,
          Math.round(((usageData?.members ?? 0) / membersLimit) * 100),
        );

  return (
    <OrgShell org={orgKey} orgName={orgName} role={role}>
      <PageHeader
        title="用量与账单。"
        subtitle="当前周期的运行、席位和工作区；额度只影响新任务，不删除已有数据。"
        actions={
          canManageBilling ? (
            <>
              <button
                type="button"
                onClick={exportUsage}
                disabled={busy}
                className={buttonSecondaryClass}
              >
                导出用量 CSV
              </button>
              <button
                type="button"
                onClick={openPortal}
                disabled={busy}
                className={buttonPrimaryClass}
              >
                {busy ? "处理中…" : "管理订阅"}
              </button>
            </>
          ) : null
        }
      />

      {!canManageBilling ? (
        <div className="mt-5 rounded-[12px] bg-paper-deep px-4 py-3 text-sm text-ink-muted">
          只有组织所有者和财务角色可以查看订阅和账单门户。你可以查看自己的权限范围。
        </div>
      ) : null}
      {entitlementList?.read_only ? (
        <div className="mt-5 rounded-[12px] bg-danger-soft px-4 py-3 text-sm text-danger">
          <strong>当前为只读。</strong>{" "}
          订阅已取消或欠费超过宽限期；读取和导出仍可用，新运行、成员和 Chat
          调用会被拒绝。
          {canManageBilling ? (
            <button
              type="button"
              onClick={openPortal}
              className="ml-2 font-semibold underline underline-offset-4"
            >
              恢复订阅
            </button>
          ) : null}
        </div>
      ) : status === "past_due" ? (
        <div className="mt-5 rounded-[12px] bg-warning-soft px-4 py-3 text-sm text-warning-ink">
          <strong>付款逾期。</strong> 7
          天宽限期内仍可运行；宽限期结束后工作区会变为只读。请更新支付方式。
          {canManageBilling ? (
            <button
              type="button"
              onClick={openPortal}
              className="ml-2 font-semibold underline underline-offset-4"
            >
              更新支付方式
            </button>
          ) : null}
        </div>
      ) : null}
      {error ? <FormError>{error}</FormError> : null}

      <div className="mt-5 grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <StatCard
          label="当前计划"
          value={plan}
          detail={
            subscription.data?.current_period_end
              ? `续期 ${formatDateTime(subscription.data.current_period_end)}`
              : status
          }
          tone={status === "past_due" ? "warn" : undefined}
        />
        <StatCard
          label="本月运行"
          value={`${usageData?.runs ?? 0}${runsLimit === -1 ? "" : ` / ${runsLimit}`}`}
          detail="Agent 回合与直接调用"
        />
        <StatCard
          label="组织席位"
          value={`${usageData?.members ?? 0}${membersLimit === -1 ? "" : ` / ${membersLimit}`}`}
          detail="组织成员"
        />
        <StatCard
          label="工作区"
          value={`${usageData?.workspaces ?? 0}${workspacesLimit === -1 ? "" : ` / ${workspacesLimit}`}`}
          detail="绑定到组织"
        />
      </div>

      <div className="mt-4 grid gap-4 lg:grid-cols-[minmax(0,1fr)_340px]">
        <Card>
          <CardHead title="额度使用" meta="CURRENT PERIOD" />
          <div className="mt-4 space-y-4">
            {[
              {
                label: "运行",
                value: usageData?.runs ?? 0,
                limit: runsLimit,
                pct: runsPct,
              },
              {
                label: "工作区",
                value: usageData?.workspaces ?? 0,
                limit: workspacesLimit,
                pct: workspacesPct,
              },
              {
                label: "成员",
                value: usageData?.members ?? 0,
                limit: membersLimit,
                pct: membersPct,
              },
            ].map((item) => (
              <div key={item.label}>
                <div className="flex items-center justify-between gap-3 text-[13px]">
                  <span className="font-semibold">{item.label}</span>
                  <span className="text-ink-muted">
                    {item.value}{" "}
                    {item.limit === -1 ? "/ 不限" : `/ ${item.limit}`}
                  </span>
                </div>
                <div className="mt-1.5 h-2 overflow-hidden rounded-full bg-paper-deep">
                  <div
                    className={`h-full rounded-full ${
                      item.pct >= 100
                        ? "bg-danger"
                        : item.pct >= 80
                          ? "bg-butter"
                          : "bg-ember"
                    }`}
                    style={{
                      width: `${item.limit === -1 ? 4 : Math.max(item.pct, 2)}%`,
                    }}
                  />
                </div>
              </div>
            ))}
          </div>
          <p className="mt-4 text-[12px] leading-relaxed text-ink-muted">
            超过额度会返回 402 entitlement_exceeded；已有任务和产物不会被删除。
          </p>
        </Card>

        <Card>
          <CardHead title="订阅状态" />
          <dl className="mt-3 space-y-2.5 text-[13px]">
            <div className="flex items-center justify-between gap-3">
              <dt className="text-ink-muted">计划</dt>
              <dd className="font-semibold">{plan}</dd>
            </div>
            <div className="flex items-center justify-between gap-3">
              <dt className="text-ink-muted">状态</dt>
              <dd>
                <Pill
                  tone={
                    status === "active"
                      ? "ok"
                      : status === "past_due"
                        ? "danger"
                        : "warn"
                  }
                >
                  {status}
                </Pill>
              </dd>
            </div>
            <div className="flex items-center justify-between gap-3">
              <dt className="text-ink-muted">运行上限</dt>
              <dd>{runsLimit === -1 ? "不限" : `${runsLimit} / 月`}</dd>
            </div>
            <div className="flex items-center justify-between gap-3">
              <dt className="text-ink-muted">席位上限</dt>
              <dd>{membersLimit === -1 ? "不限" : membersLimit}</dd>
            </div>
          </dl>
          {canManageBilling && plan !== "enterprise" ? (
            <div className="mt-4 flex flex-wrap gap-2 border-t border-line pt-3">
              {plan !== "team" ? (
                <button
                  type="button"
                  onClick={() => startCheckout("team")}
                  disabled={busy}
                  className={buttonPrimaryClass}
                >
                  升级 Team
                </button>
              ) : null}
              <button
                type="button"
                onClick={() => startCheckout("enterprise")}
                disabled={busy}
                className={buttonSecondaryClass}
              >
                升级 Enterprise
              </button>
            </div>
          ) : null}
          <p className="mt-3 text-[12px] leading-relaxed text-ink-muted">
            订阅和发票由 Stripe 托管；本页只展示同步后的状态。未配置 Stripe
            时结账按钮会返回明确的未配置错误。
          </p>
        </Card>
      </div>
    </OrgShell>
  );
}
