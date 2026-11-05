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
import { roleLabel } from "@/lib/issues";
import {
  buttonPrimaryClass,
  FormError,
  inputClass,
  TextField,
} from "@/components/ui/form";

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
        `/api/workspaces/${encodeURIComponent(slug)}/invitations/${id}`,
        { method: "DELETE" },
      );
      await queryClient.invalidateQueries({ queryKey: ["invitations", slug] });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "撤销失败，请重试。");
    }
    setRevoking(null);
  }

  return (
    <div className="hp-rise">
      <div className="flex flex-wrap items-end justify-between gap-7">
        <div>
          <h1 className="max-w-[900px] overflow-hidden font-display text-[clamp(36px,4vw,52px)] font-medium leading-[1.08] tracking-[-0.045em]">
            <span className="hp-title-reveal">工作区里的人。</span>
          </h1>
          <p className="mt-3.5 max-w-[650px] text-base leading-[1.65] text-ink-muted">
            角色决定谁可以管理工作区、邀请成员和推进路线。观察者可以查看和评论，但不能改工作流。
          </p>
        </div>
      </div>

      {membership?.role === "viewer" ? (
        <div className="mt-5 rounded-[14px] bg-warning-soft px-4 py-3 text-[13px] leading-[1.6] text-[#6b4a16]">
          <strong className="text-[#4d3208]">你是观察者。</strong>{" "}
          可以查看任务、交接包和运行日志，也可以写评论；批准、退回、改派和派发只读。
        </div>
      ) : null}

      <section className="mt-6 overflow-hidden rounded-[24px] bg-paper-raised">
        <div className="flex items-center justify-between px-6 py-5">
          <h2 className="text-lg font-semibold tracking-[-0.02em]">成员</h2>
          <span className="text-[13px] text-ink-muted">
            {members.data ? `共 ${members.data.members.length} 人` : "—"}
          </span>
        </div>

        {members.isPending ? (
          <div className="px-6 pb-6" aria-busy="true">
            {[0, 1, 2].map((index) => (
              <div key={index} className="mb-2 h-16 animate-pulse rounded-[12px] bg-paper" />
            ))}
          </div>
        ) : members.isError ? (
          <div className="px-6 pb-6">
            <p className="text-[13px] text-ink-muted">成员名单加载失败。</p>
            <button
              type="button"
              onClick={() => members.refetch()}
              className="mt-3 rounded-[10px] bg-paper-deep px-3.5 py-2 text-sm font-semibold hover:bg-line"
            >
              重试
            </button>
          </div>
        ) : (
          <ul className="px-3 pb-3">
            {members.data.members.map((member) => (
              <li
                key={member.user_id}
                className="flex flex-wrap items-center justify-between gap-3 rounded-[14px] px-3 py-3 transition-colors hover:bg-paper"
              >
                <div className="flex min-w-0 items-center gap-3">
                  <span
                    aria-hidden="true"
                    className="flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-paper-deep font-display text-sm font-semibold text-ink"
                  >
                    {member.display_name.slice(0, 1).toUpperCase()}
                  </span>
                  <div className="min-w-0">
                    <p className="truncate text-[15px] font-semibold">
                      {member.display_name}
                    </p>
                    <p className="truncate text-[12px] text-ink-muted">
                      {member.email}
                    </p>
                  </div>
                </div>
                <span
                  className={`rounded-full px-2.5 py-1 text-[11px] font-semibold ${
                    roleStyles[member.role] ?? roleStyles.member
                  }`}
                >
                  {roleLabel(member.role)}
                </span>
              </li>
            ))}
          </ul>
        )}
      </section>

      {canManage ? (
        <section className="mt-4 grid gap-4 lg:grid-cols-[minmax(0,1.1fr)_minmax(0,0.9fr)]">
          <div className="rounded-[24px] bg-paper-raised p-6">
            <h2 className="text-lg font-semibold tracking-[-0.02em]">邀请成员</h2>
            <p className="mt-2 text-[13px] leading-[1.6] text-ink-muted">
              邀请链接绑定邮箱，7 天内有效。对方需要先用同一邮箱注册，再打开链接接受。
            </p>

            <form className="mt-4 space-y-4" onSubmit={invite} noValidate>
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
              <div>
                <label htmlFor="invite-role" className="block text-sm font-medium">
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

              {error ? <FormError>{error}</FormError> : null}

              <button
                type="submit"
                className={buttonPrimaryClass}
                disabled={pending || email.trim() === ""}
              >
                {pending ? "正在发送…" : "发送邀请"}
              </button>
            </form>

            {devURL ? (
              <p className="mt-4 rounded-[10px] bg-paper p-3 text-[13px]">
                开发环境邀请链接：
                <a
                  className="ml-1 break-all font-semibold text-ember-strong underline underline-offset-4"
                  href={devURL}
                >
                  打开邀请链接
                </a>
              </p>
            ) : null}
          </div>

          <div className="rounded-[24px] bg-paper-raised p-6">
            <h2 className="text-lg font-semibold tracking-[-0.02em]">待接受的邀请</h2>
            {invitations.isPending ? (
              <p className="mt-3 text-[13px] text-ink-muted">正在加载邀请…</p>
            ) : invitations.isError ? (
              <p className="mt-3 text-[13px] text-ink-muted">邀请列表加载失败。</p>
            ) : invitations.data.invitations.length === 0 ? (
              <p className="mt-3 text-[13px] text-ink-muted">没有待接受的邀请。</p>
            ) : (
              <ul className="mt-2">
                {invitations.data.invitations.map((invitation) => (
                  <li
                    key={invitation.id}
                    className="flex flex-wrap items-center justify-between gap-3 border-b border-line py-3 last:border-b-0"
                  >
                    <div className="min-w-0">
                      <p className="truncate text-[13px] font-semibold">
                        {invitation.email}
                      </p>
                      <p className="text-[12px] text-ink-muted">
                        {roleLabel(invitation.role)} · 有效期至{" "}
                        {new Date(invitation.expires_at).toLocaleDateString("zh-CN")}
                      </p>
                    </div>
                    <button
                      type="button"
                      onClick={() => revoke(invitation.id)}
                      disabled={revoking === invitation.id}
                      className="rounded-[9px] bg-paper-deep px-3 py-1.5 text-[12px] font-semibold hover:bg-line disabled:opacity-60"
                    >
                      {revoking === invitation.id ? "正在撤销…" : "撤销"}
                    </button>
                  </li>
                ))}
              </ul>
            )}
          </div>
        </section>
      ) : null}
    </div>
  );
}
