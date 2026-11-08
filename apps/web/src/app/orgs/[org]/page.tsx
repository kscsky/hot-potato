"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { OrganizationMember } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import {
  useOrganization,
  useOrganizationEntitlements,
  useOrganizationMembers,
  useOrganizationSubscription,
  useOrganizationUsage,
  useOrganizationWorkspaces,
} from "@/lib/hooks/platform-v2";
import { formatDateTime, roleLabel } from "@/lib/issues";
import { OrgShell } from "@/components/org/org-shell";
import {
  buttonGhostClass,
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
  inputClass,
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

export default function OrganizationDetailPage() {
  const params = useParams<{ org: string }>();
  const orgKey = params.org;
  const me = useMe();
  const org = useOrganization(orgKey);
  const members = useOrganizationMembers(orgKey);
  const workspaces = useOrganizationWorkspaces(orgKey);
  const subscription = useOrganizationSubscription(orgKey);
  const entitlements = useOrganizationEntitlements(orgKey);
  const usage = useOrganizationUsage(orgKey);
  const queryClient = useQueryClient();

  const [inviteEmail, setInviteEmail] = useState("");
  const [inviteRole, setInviteRole] = useState("member");
  const [workspaceName, setWorkspaceName] = useState("");
  const [workspaceSlug, setWorkspaceSlug] = useState("");
  const [bindId, setBindId] = useState("");
  const [editingMember, setEditingMember] = useState<string | null>(null);
  const [editRole, setEditRole] = useState("member");
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const currentMember = (members.data?.members ?? []).find(
    (member) => member.user_id === me.data?.user.id,
  );
  const role = currentMember?.role;
  const canManage = role === "owner" || role === "admin";
  const isOwner = role === "owner";
  const orgName = org.data?.name ?? "组织";

  async function invite() {
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      await apiFetch(`/api/orgs/${encodeURIComponent(orgKey)}/members`, {
        method: "POST",
        body: { email: inviteEmail, role: inviteRole },
      });
      setInviteEmail("");
      setNotice("成员已加入组织。");
      await queryClient.invalidateQueries({
        queryKey: ["organization-members", orgKey],
      });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "邀请失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  async function updateRole(userId: string) {
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      await apiFetch(
        `/api/orgs/${encodeURIComponent(orgKey)}/members/${encodeURIComponent(userId)}`,
        { method: "PATCH", body: { role: editRole } },
      );
      setEditingMember(null);
      await queryClient.invalidateQueries({
        queryKey: ["organization-members", orgKey],
      });
    } catch (err) {
      setError(
        err instanceof ApiError && err.code === "last_owner"
          ? "组织必须至少保留一个所有者。"
          : err instanceof ApiError
            ? err.message
            : "角色修改失败，请重试。",
      );
    } finally {
      setBusy(false);
    }
  }

  async function removeMember(userId: string) {
    if (!window.confirm("把这位成员移出组织？他们仍可保留独立工作区。")) return;
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      await apiFetch(
        `/api/orgs/${encodeURIComponent(orgKey)}/members/${encodeURIComponent(userId)}`,
        { method: "DELETE" },
      );
      await queryClient.invalidateQueries({
        queryKey: ["organization-members", orgKey],
      });
    } catch (err) {
      setError(
        err instanceof ApiError && err.code === "last_owner"
          ? "不能移除最后一名所有者。"
          : err instanceof ApiError
            ? err.message
            : "移除失败，请重试。",
      );
    } finally {
      setBusy(false);
    }
  }

  async function createWorkspace() {
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      await apiFetch(`/api/orgs/${encodeURIComponent(orgKey)}/workspaces`, {
        method: "POST",
        body: { name: workspaceName, slug: workspaceSlug },
      });
      setWorkspaceName("");
      setWorkspaceSlug("");
      setNotice("工作区已创建并绑定到组织。");
      await queryClient.invalidateQueries({
        queryKey: ["organization-workspaces", orgKey],
      });
      await queryClient.invalidateQueries({ queryKey: ["me"] });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "创建工作区失败。");
    } finally {
      setBusy(false);
    }
  }

  async function bindWorkspace() {
    if (!bindId) return;
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      await apiFetch(`/api/orgs/${encodeURIComponent(orgKey)}/workspaces`, {
        method: "POST",
        body: { workspace_id: bindId },
      });
      setBindId("");
      setNotice("工作区已绑定到组织。");
      await queryClient.invalidateQueries({
        queryKey: ["organization-workspaces", orgKey],
      });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "绑定失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  async function unbindWorkspace(workspaceId: string) {
    if (!window.confirm("解绑工作区？工作区会保持独立，不会删除数据。")) return;
    setBusy(true);
    setError(null);
    try {
      await apiFetch(
        `/api/orgs/${encodeURIComponent(orgKey)}/workspaces/${encodeURIComponent(workspaceId)}`,
        { method: "DELETE" },
      );
      await queryClient.invalidateQueries({
        queryKey: ["organization-workspaces", orgKey],
      });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "解绑失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  if (org.isPending || members.isPending) {
    return (
      <OrgShell org={orgKey} orgName={orgName}>
        <LoadingBlock rows={3} label="正在加载组织…" />
      </OrgShell>
    );
  }
  if (org.isError) {
    return (
      <OrgShell org={orgKey} orgName={orgName}>
        <ErrorState error={org.error} onRetry={() => org.refetch()} />
      </OrgShell>
    );
  }

  const boundWorkspaceIds = new Set(
    (workspaces.data?.workspaces ?? []).map((workspace) => workspace.id),
  );
  const availableWorkspaces = (me.data?.memberships ?? []).filter(
    (membership) => !boundWorkspaceIds.has(membership.workspace_id),
  );
  const memberList = members.data?.members ?? [];
  const ownerCount = memberList.filter(
    (member) => member.role === "owner",
  ).length;

  return (
    <OrgShell org={orgKey} orgName={orgName} role={role}>
      <PageHeader
        title={`${orgName}。`}
        subtitle={`/o/${org.data?.slug} · 创建于 ${formatDateTime(org.data?.created_at ?? "")}`}
        actions={
          <>
            <Link
              href={`/orgs/${orgKey}/billing`}
              className={buttonSecondaryClass}
            >
              用量与账单
            </Link>
            {canManage ? (
              <Link href={`/orgs/${orgKey}/sso`} className={buttonPrimaryClass}>
                SSO 配置
              </Link>
            ) : null}
          </>
        }
      />

      {notice ? (
        <div className="mt-5 rounded-[12px] bg-success-soft px-4 py-3 text-sm text-leaf">
          {notice}
        </div>
      ) : null}
      {error ? <FormError>{error}</FormError> : null}
      {!canManage ? (
        <div className="mt-5 rounded-[12px] bg-paper-deep px-4 py-3 text-sm text-ink-muted">
          你是组织成员，可以查看组织信息；邀请、角色和工作区绑定需要所有者或管理员。
        </div>
      ) : null}

      <div className="mt-5 grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <StatCard
          label="组织成员"
          value={memberList.length}
          detail={`${ownerCount} 位所有者`}
        />
        <StatCard
          label="绑定工作区"
          value={workspaces.data?.workspaces.length ?? "—"}
          detail={`上限 ${entitlements.data?.workspaces === -1 ? "不限" : (entitlements.data?.workspaces ?? "—")}`}
        />
        <StatCard
          label="本月运行"
          value={usage.data?.runs ?? "—"}
          detail={`上限 ${entitlements.data?.runs_per_month === -1 ? "不限" : (entitlements.data?.runs_per_month ?? "—")}`}
        />
        <StatCard
          label="订阅"
          value={subscription.data?.plan ?? "free"}
          detail={subscription.data?.status ?? "active"}
          tone={subscription.data?.status === "past_due" ? "warn" : undefined}
        />
      </div>

      <div className="mt-5 grid gap-4 lg:grid-cols-[minmax(0,1fr)_340px]">
        <Card>
          <CardHead
            title="组织成员"
            actions={<Pill>{memberList.length} 人</Pill>}
          />
          <ul className="mt-3 divide-y divide-line">
            {memberList.map((member: OrganizationMember) => (
              <li
                key={member.user_id}
                className="flex flex-wrap items-center gap-3 py-3"
              >
                <span className="inline-flex h-9 w-9 items-center justify-center rounded-full bg-teal-soft text-[13px] font-semibold text-ember-strong">
                  {member.display_name.slice(0, 1)}
                </span>
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-[14px] font-semibold">
                    {member.display_name}
                    {member.user_id === me.data?.user.id ? "（你）" : ""}
                  </span>
                  <span className="block truncate text-[12px] text-ink-muted">
                    {member.email}
                  </span>
                </span>
                {editingMember === member.user_id ? (
                  <span className="flex flex-wrap items-center gap-2 rounded-[10px] bg-paper p-2">
                    <select
                      value={editRole}
                      onChange={(event) => setEditRole(event.target.value)}
                      className="rounded-[8px] border border-line bg-paper-raised px-2 py-1.5 text-[12px]"
                    >
                      <option value="member">成员</option>
                      <option value="billing">财务</option>
                      <option value="admin">管理员</option>
                      <option value="owner">所有者</option>
                    </select>
                    <button
                      type="button"
                      onClick={() => updateRole(member.user_id)}
                      disabled={busy}
                      className="text-[12px] font-semibold text-ember-strong"
                    >
                      保存
                    </button>
                    <button
                      type="button"
                      onClick={() => removeMember(member.user_id)}
                      disabled={
                        busy || (member.role === "owner" && ownerCount <= 1)
                      }
                      className="text-[12px] font-semibold text-danger disabled:opacity-40"
                    >
                      移除
                    </button>
                    <button
                      type="button"
                      onClick={() => setEditingMember(null)}
                      className="text-[12px] text-ink-muted"
                    >
                      取消
                    </button>
                  </span>
                ) : (
                  <>
                    <Pill tone={member.role === "owner" ? "warn" : "muted"}>
                      {roleLabel(member.role)}
                    </Pill>
                    {canManage ? (
                      <button
                        type="button"
                        onClick={() => {
                          setEditingMember(member.user_id);
                          setEditRole(member.role);
                        }}
                        className="text-[12px] font-semibold text-ink-muted hover:text-ink"
                      >
                        管理
                      </button>
                    ) : null}
                  </>
                )}
              </li>
            ))}
          </ul>
          {canManage ? (
            <div className="mt-4 rounded-[12px] bg-paper p-3">
              <p className="text-[13px] font-semibold">添加成员</p>
              <p className="mt-0.5 text-[12px] text-ink-muted">
                对方需要已经注册 Hot Potato；组织邀请邮件会在后续批次接入。
              </p>
              <div className="mt-2 flex flex-wrap gap-2">
                <input
                  value={inviteEmail}
                  onChange={(event) => setInviteEmail(event.target.value)}
                  placeholder="member@example.com"
                  className={`${inputClass} mt-0 min-w-[220px] flex-1`}
                />
                <select
                  value={inviteRole}
                  onChange={(event) => setInviteRole(event.target.value)}
                  className="rounded-[10px] border border-line bg-paper-raised px-3 py-2.5 text-sm"
                >
                  <option value="member">成员</option>
                  <option value="billing">财务</option>
                  <option value="admin">管理员</option>
                </select>
                <button
                  type="button"
                  onClick={invite}
                  disabled={busy || !inviteEmail.trim()}
                  className={buttonPrimaryClass}
                >
                  添加
                </button>
              </div>
            </div>
          ) : null}
        </Card>

        <aside className="space-y-4">
          <Card>
            <CardHead
              title="工作区"
              actions={<Pill>{workspaces.data?.workspaces.length ?? 0}</Pill>}
            />
            <ul className="mt-2 space-y-1">
              {(workspaces.data?.workspaces ?? []).map((workspace) => (
                <li
                  key={workspace.id}
                  className="flex items-center justify-between gap-2 rounded-[8px] px-2 py-2 text-[13px]"
                >
                  <Link
                    href={`/w/${workspace.slug}`}
                    className="min-w-0 truncate hover:text-ember-strong"
                  >
                    {workspace.name}
                  </Link>
                  {canManage ? (
                    <button
                      type="button"
                      onClick={() => unbindWorkspace(workspace.id)}
                      disabled={busy}
                      className="text-[11px] text-ink-muted hover:text-danger"
                    >
                      解绑
                    </button>
                  ) : null}
                </li>
              ))}
              {(workspaces.data?.workspaces ?? []).length === 0 ? (
                <li className="px-2 py-2 text-[12px] text-ink-muted">
                  还没有绑定工作区。
                </li>
              ) : null}
            </ul>
            {canManage ? (
              <div className="mt-3 space-y-2 border-t border-line pt-3">
                <input
                  value={workspaceName}
                  onChange={(event) => setWorkspaceName(event.target.value)}
                  placeholder="新工作区名称"
                  className={`${inputClass} mt-0`}
                />
                <input
                  value={workspaceSlug}
                  onChange={(event) => setWorkspaceSlug(event.target.value)}
                  placeholder="url-slug（可选）"
                  className={`${inputClass} mt-0`}
                />
                <button
                  type="button"
                  onClick={createWorkspace}
                  disabled={busy || !workspaceName.trim()}
                  className={`${buttonPrimaryClass} w-full`}
                >
                  创建并绑定
                </button>
                {availableWorkspaces.length > 0 ? (
                  <>
                    <select
                      value={bindId}
                      onChange={(event) => setBindId(event.target.value)}
                      className="w-full rounded-[10px] border border-line bg-paper-raised px-3 py-2.5 text-sm"
                    >
                      <option value="">绑定已有工作区</option>
                      {availableWorkspaces.map((item) => (
                        <option
                          key={item.workspace_id}
                          value={item.workspace_id}
                        >
                          {item.workspace_name}
                        </option>
                      ))}
                    </select>
                    <button
                      type="button"
                      onClick={bindWorkspace}
                      disabled={busy || !bindId}
                      className={`${buttonGhostClass} w-full`}
                    >
                      绑定
                    </button>
                  </>
                ) : null}
              </div>
            ) : null}
          </Card>

          <Card>
            <CardHead title="企业登录" />
            <p className="mt-2 text-[12px] leading-relaxed text-ink-muted">
              {isOwner
                ? "配置 OIDC 和域名后，组织成员可以用企业账号登录。"
                : "只有组织所有者可以修改 SSO 配置。"}
            </p>
            <Link
              href={`/orgs/${orgKey}/sso`}
              className="mt-3 inline-flex text-[13px] font-semibold text-ember-strong"
            >
              查看 SSO →
            </Link>
          </Card>
        </aside>
      </div>
    </OrgShell>
  );
}
