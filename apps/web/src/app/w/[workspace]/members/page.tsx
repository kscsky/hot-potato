"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useParams } from "next/navigation";
import { useState, type FormEvent } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type {
  CreateInvitationResponse,
  InvitationsResponse,
  MembersResponse,
} from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { useAgents } from "@/lib/hooks/workspace-data";
import { roleLabel, formatDateTime } from "@/lib/issues";
import {
  buttonPrimaryClass,
  FormError,
  inputClass,
  TextField,
} from "@/components/ui/form";
import { NoticeBanner } from "@/components/ui/notice-banner";
import { HolderAvatar } from "@/components/ui/holder-avatar";

const roleStyles: Record<string, string> = {
  owner: "bg-warning-soft text-[#865814]",
  admin: "bg-teal-soft text-ember-strong",
  member: "bg-paper-deep text-ink",
  viewer: "bg-paper-deep text-ink-muted",
};

export default function MembersPage() {
  const params = useParams<{ workspace: string }>();
  const slug = params.workspace;
  const me = useMe();
  const agents = useAgents(slug);
  const queryClient = useQueryClient();

  const membership = me.data?.memberships.find(
    (item) => item.workspace_slug === slug,
  );
  const canManage =
    membership?.role === "owner" || membership?.role === "admin";

  const members = useQuery({
    queryKey: ["members", slug],
    queryFn: () =>
      apiFetch<MembersResponse>(
        `/api/workspaces/${encodeURIComponent(slug)}/members`,
      ),
  });

  const invitations = useQuery({
    queryKey: ["invitations", slug],
    queryFn: () =>
      apiFetch<InvitationsResponse>(
        `/api/workspaces/${encodeURIComponent(slug)}/invitations`,
      ),
    enabled: canManage,
  });

  const [email, setEmail] = useState("");
  const [role, setRole] = useState("member");
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);
  const [devURL, setDevURL] = useState<string | null>(null);
  const [revoking, setRevoking] = useState<string | null>(null);
  const [editingMember, setEditingMember] = useState<string | null>(null);
  const [editRole, setEditRole] = useState("member");
  const [memberBusy, setMemberBusy] = useState(false);
  const [memberNotice, setMemberNotice] = useState<string | null>(null);

  async function invite(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPending(true);
    setError(null);
    setFieldErrors({});
    setDevURL(null);
    try {
      const created = await apiFetch<CreateInvitationResponse>(
        `/api/workspaces/${encodeURIComponent(slug)}/invitations`,
        { method: "POST", body: { email, role } },
      );
      setEmail("");
      setDevURL(created.dev_accept_url ?? null);
      await queryClient.invalidateQueries({ queryKey: ["invitations", slug] });
      await queryClient.invalidateQueries({ queryKey: ["members", slug] });
    } catch (err) {
      if (err instanceof ApiError) {
        setError(err.message);
        setFieldErrors(err.fields);
      } else {
        setError("邀请发送失败，请重试。");
      }
    }
    setPending(false);
  }

  async function revoke(id: string) {
    setRevoking(id);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/invitations/${encodeURIComponent(id)}`,
        { method: "DELETE" },
      );
      await queryClient.invalidateQueries({ queryKey: ["invitations", slug] });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "撤销失败，请重试。");
    }
    setRevoking(null);
  }

  function beginEdit(userId: string, currentRole: string) {
    setEditingMember(userId);
    setEditRole(currentRole);
    setMemberNotice(null);
    setError(null);
  }

  async function saveRole(userId: string) {
    setMemberBusy(true);
    setError(null);
    setMemberNotice(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/members/${encodeURIComponent(userId)}`,
        { method: "PATCH", body: { role: editRole } },
      );
      await queryClient.invalidateQueries({ queryKey: ["members", slug] });
      await queryClient.invalidateQueries({ queryKey: ["agents", slug] });
      setEditingMember(null);
    } catch (err) {
      if (err instanceof ApiError && err.code === "last_owner") {
        setMemberNotice(
          "不能移除最后一名所有者。请先把另一位成员提升为所有者。",
        );
      } else {
        setError(
          err instanceof ApiError ? err.message : "角色修改失败，请重试。",
        );
      }
    } finally {
      setMemberBusy(false);
    }
  }

  async function removeMember(userId: string) {
    if (!window.confirm("确定把这位成员移出工作区？他们的评论和历史会保留。")) {
      return;
    }
    setMemberBusy(true);
    setError(null);
    setMemberNotice(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/members/${encodeURIComponent(userId)}`,
        { method: "DELETE" },
      );
      await queryClient.invalidateQueries({ queryKey: ["members", slug] });
      setEditingMember(null);
    } catch (err) {
      if (err instanceof ApiError && err.code === "last_owner") {
        setMemberNotice(
          "不能移除最后一名所有者。请先把另一位成员提升为所有者。",
        );
      } else {
        setError(err instanceof ApiError ? err.message : "移除失败，请重试。");
      }
    } finally {
      setMemberBusy(false);
    }
  }

  const agentList = agents.data?.agents ?? [];
  const pendingInvitations = invitations.data?.invitations ?? [];

  return (
    <div className="hp-rise">
      <div className="flex flex-wrap items-end justify-between gap-7">
        <div>
          <h1 className="max-w-[900px] overflow-hidden font-display text-[clamp(36px,4vw,52px)] font-medium leading-[1.08] tracking-[-0.045em]">
            <span className="hp-title-reveal">成员与角色。</span>
          </h1>
          <p className="mt-3.5 max-w-[680px] text-base leading-[1.65] text-ink-muted">
            谁能管理这个工作区、谁能新建路线、谁只能查看，都在这里。
          </p>
        </div>
      </div>

      {membership?.role === "viewer" ? (
        <NoticeBanner>
          <strong>你是观察者，不能邀请或修改成员角色。</strong>{" "}
          可以查看成员名单、角色和借出关系；评论仍然可以写。
        </NoticeBanner>
      ) : null}

      {canManage ? (
        <section className="mt-5 rounded-[18px] bg-paper-raised p-5">
          <div className="flex items-center justify-between gap-3">
            <h2 className="text-base font-semibold">邀请成员</h2>
            <span className="text-[13px] text-ink-muted">INVITE</span>
          </div>
          <p className="mt-1.5 text-[13px] leading-relaxed text-ink-muted">
            邀请链接绑定邮箱，7
            天内有效。对方需要先用同一邮箱注册，再打开链接接受。
          </p>

          <form
            className="mt-4 grid gap-4 sm:grid-cols-2"
            onSubmit={invite}
            noValidate
          >
            <div className="sm:col-span-2">
              <TextField
                id="invite-email"
                name="email"
                type="email"
                label="邮箱"
                placeholder="teammate@example.com"
                value={email}
                onChange={(event) => setEmail(event.target.value)}
                error={fieldErrors.email}
                required
              />
            </div>
            <div>
              <label
                htmlFor="invite-role"
                className="block text-[13px] font-semibold"
              >
                角色
              </label>
              <select
                id="invite-role"
                name="role"
                value={role}
                onChange={(event) => setRole(event.target.value)}
                className={inputClass}
              >
                <option value="member">成员</option>
                <option value="admin">管理员</option>
                <option value="viewer">观察者（只读）</option>
              </select>
              {fieldErrors.role ? (
                <p className="mt-1.5 text-sm text-danger">{fieldErrors.role}</p>
              ) : null}
            </div>
            <div className="flex items-end">
              <button
                type="submit"
                className={`${buttonPrimaryClass} w-full`}
                disabled={pending || email.trim() === ""}
              >
                {pending ? "正在发送…" : "发送邀请"}
              </button>
            </div>
          </form>

          {devURL ? (
            <p className="mt-3 rounded-[10px] bg-paper p-3 text-[13px]">
              开发环境邀请链接：
              <a
                className="ml-1 break-all font-semibold text-ember-strong underline underline-offset-4"
                href={devURL}
              >
                打开邀请链接
              </a>
            </p>
          ) : null}
          {error ? <FormError>{error}</FormError> : null}
          {memberNotice ? <NoticeBanner>{memberNotice}</NoticeBanner> : null}

          {invitations.isPending ? (
            <div className="mt-4" aria-busy="true">
              <div className="h-11 animate-pulse rounded-[10px] bg-paper" />
            </div>
          ) : invitations.isError ? (
            <div className="mt-4">
              <p className="text-[13px] text-ink-muted">待接受邀请加载失败。</p>
              <button
                type="button"
                onClick={() => invitations.refetch()}
                className="mt-3 rounded-[10px] bg-paper-deep px-3.5 py-2 text-sm font-semibold hover:bg-line"
              >
                重新加载
              </button>
            </div>
          ) : pendingInvitations.length > 0 ? (
            <div className="mt-4 grid gap-2">
              {pendingInvitations.map((invitation) => (
                <div
                  key={invitation.id}
                  className="flex flex-wrap items-center justify-between gap-3 rounded-[10px] bg-paper-deep px-3.5 py-2.5"
                >
                  <span className="flex min-w-0 items-center gap-2.5">
                    <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-paper-raised text-[12px] font-semibold">
                      待
                    </span>
                    <span className="min-w-0">
                      <span className="block truncate text-[13px] font-semibold">
                        {invitation.email}
                      </span>
                      <span className="block text-[12px] text-ink-muted">
                        {roleLabel(invitation.role)} · 邀请待接受 · 有效期至{" "}
                        {formatDateTime(invitation.expires_at)}
                      </span>
                    </span>
                  </span>
                  <button
                    type="button"
                    onClick={() => revoke(invitation.id)}
                    disabled={revoking === invitation.id}
                    className="text-[12px] font-semibold text-danger hover:underline disabled:opacity-60"
                  >
                    {revoking === invitation.id ? "正在撤销…" : "撤销"}
                  </button>
                </div>
              ))}
            </div>
          ) : null}
        </section>
      ) : null}

      <section className="mt-4 overflow-hidden rounded-[18px] bg-paper-raised">
        <div className="flex items-center justify-between px-5 pb-2.5 pt-[18px]">
          <h2 className="text-base font-semibold">成员</h2>
          <span className="text-[13px] text-ink-muted">
            {members.data ? `共 ${members.data.members.length} 人` : "—"}
          </span>
        </div>

        {members.isPending ? (
          <div className="px-5 pb-5" aria-busy="true">
            {[0, 1, 2].map((index) => (
              <div
                key={index}
                className="mb-2 h-16 animate-pulse rounded-[12px] bg-paper"
              />
            ))}
          </div>
        ) : members.isError ? (
          <div className="px-5 pb-5">
            <p className="text-[13px] text-ink-muted">成员名单加载失败。</p>
            <button
              type="button"
              onClick={() => members.refetch()}
              className="mt-3 rounded-[10px] bg-paper-deep px-3.5 py-2 text-sm font-semibold hover:bg-line"
            >
              重新加载
            </button>
          </div>
        ) : (
          <ul className="px-2.5 pb-2.5">
            {members.data.members.map((member) => {
              const owned = agentList.filter(
                (agent) => agent.owner_user_id === member.user_id,
              );
              return (
                <li
                  key={member.user_id}
                  className="flex flex-wrap items-center justify-between gap-3 rounded-[12px] px-3 py-3 transition-colors hover:bg-paper"
                >
                  <div className="flex min-w-0 items-center gap-3">
                    <HolderAvatar
                      kind="member"
                      label={member.display_name}
                      size="lg"
                    />
                    <div className="min-w-0">
                      <p className="truncate text-[15px] font-semibold">
                        {member.display_name}
                      </p>
                      <p className="truncate text-[12px] text-ink-muted">
                        {member.email}
                      </p>
                    </div>
                  </div>
                  <div className="flex flex-wrap items-center justify-end gap-2">
                    {owned.length > 0 ? (
                      <>
                        {owned.slice(0, 2).map((agent) => (
                          <span
                            key={agent.id}
                            className="rounded-full bg-teal-soft px-2.5 py-1 text-[12px] font-medium text-ember-strong"
                          >
                            借出 {agent.name}
                          </span>
                        ))}
                        {owned.length > 2 ? (
                          <span className="text-[12px] text-ink-muted">
                            +{owned.length - 2} 台
                          </span>
                        ) : null}
                      </>
                    ) : (
                      <span className="text-[12px] text-ink-muted">
                        未借出智能体
                      </span>
                    )}
                    {editingMember === member.user_id ? (
                      <div className="flex flex-wrap items-center gap-2 rounded-[10px] bg-paper p-2">
                        <select
                          value={editRole}
                          onChange={(event) => setEditRole(event.target.value)}
                          className="rounded-[8px] border border-line bg-paper-raised px-2 py-1.5 text-[12px]"
                          aria-label={`${member.display_name} 的角色`}
                        >
                          <option value="member">成员</option>
                          <option value="admin">管理员</option>
                          <option value="viewer">观察者</option>
                          {member.role === "owner" ? (
                            <option value="owner">所有者</option>
                          ) : null}
                        </select>
                        <button
                          type="button"
                          onClick={() => saveRole(member.user_id)}
                          disabled={memberBusy}
                          className="text-[12px] font-semibold text-ember-strong disabled:opacity-50"
                        >
                          保存
                        </button>
                        <button
                          type="button"
                          onClick={() => removeMember(member.user_id)}
                          disabled={memberBusy}
                          className="text-[12px] font-semibold text-danger disabled:opacity-50"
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
                      </div>
                    ) : (
                      <>
                        <span
                          className={`rounded-full px-2.5 py-1 text-[13px] font-semibold ${
                            roleStyles[member.role] ?? roleStyles.member
                          }`}
                        >
                          {roleLabel(member.role)}
                        </span>
                        {canManage ? (
                          <button
                            type="button"
                            onClick={() =>
                              beginEdit(member.user_id, member.role)
                            }
                            className="text-[12px] font-semibold text-ink-muted underline decoration-line underline-offset-2 hover:text-ink"
                          >
                            调整角色
                          </button>
                        ) : null}
                      </>
                    )}
                  </div>
                </li>
              );
            })}
          </ul>
        )}
      </section>
    </div>
  );
}
