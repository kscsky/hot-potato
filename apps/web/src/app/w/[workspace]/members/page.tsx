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
  owner: "bg-butter text-ink",
  admin: "border border-line bg-paper text-ink",
  member: "border border-line bg-paper-raised text-ink-muted",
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
    <div>
      <p className="font-mono text-[11px] uppercase tracking-[0.16em] text-potato">
        工作区
      </p>
      <h1 className="mt-2 font-display text-3xl font-semibold tracking-tight">
        工作区里的人。
      </h1>
      <p className="mt-2 max-w-2xl leading-relaxed text-ink-muted">
        每位成员都可以在这里创建和处理任务。角色决定谁可以管理工作区、邀请成员和强制推进路线决策。
      </p>

      <section className="mt-8 overflow-hidden rounded-lg border border-line bg-paper-raised">
        <div className="flex items-center justify-between border-b border-line px-5 py-4">
          <h2 className="font-display text-lg font-semibold">成员</h2>
          <span className="font-mono text-xs text-ink-muted">
            {members.data ? `共 ${members.data.members.length} 人` : "—"}
          </span>
        </div>

        {members.isPending ? (
          <p className="px-5 py-8 text-sm text-ink-muted">正在加载成员…</p>
        ) : members.isError ? (
          <div className="px-5 py-8">
            <p className="text-sm text-ink-muted">成员名单加载失败。</p>
            <button
              type="button"
              onClick={() => members.refetch()}
              className="mt-3 rounded-md border border-line bg-paper px-3 py-2 text-sm font-medium hover:border-potato"
            >
              重试
            </button>
          </div>
        ) : (
          <ul className="divide-y divide-line">
            {members.data.members.map((member) => (
              <li
                key={member.user_id}
                className="flex flex-wrap items-center justify-between gap-3 px-5 py-4"
              >
                <div className="flex min-w-0 items-center gap-3">
                  <span
                    aria-hidden="true"
                    className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full bg-paper font-display text-sm font-semibold"
                  >
                    {member.display_name.slice(0, 1).toUpperCase()}
                  </span>
                  <div className="min-w-0">
                    <p className="truncate font-medium">
                      {member.display_name}
                    </p>
                    <p className="truncate text-xs text-ink-muted">
                      {member.email}
                    </p>
                  </div>
                </div>
                <span
                  className={`rounded-full px-2.5 py-1 font-mono text-[11px] uppercase tracking-wider ${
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
        <section className="mt-6 rounded-lg border border-line bg-paper-raised p-5">
          <h2 className="font-display text-lg font-semibold">邀请成员</h2>
          <p className="mt-2 text-sm leading-relaxed text-ink-muted">
            邀请链接绑定邮箱，7
            天内有效。对方需要先用同一邮箱注册，再打开链接接受。
          </p>

          <form className="mt-4 space-y-4" onSubmit={invite} noValidate>
            <div className="grid gap-4 sm:grid-cols-[1fr_10rem]">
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
                <label
                  htmlFor="invite-role"
                  className="block text-sm font-medium"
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
                </select>
                {fieldErrors.role ? (
                  <p className="mt-1.5 text-sm text-danger">
                    {fieldErrors.role}
                  </p>
                ) : null}
              </div>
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
            <p className="mt-4 rounded-md border border-line bg-paper p-3 text-sm">
              开发环境邀请链接：
              <a
                className="ml-1 break-all font-medium text-ink underline decoration-potato underline-offset-4"
                href={devURL}
              >
                打开邀请链接
              </a>
            </p>
          ) : null}

          <div className="mt-6 border-t border-line pt-4">
            <h3 className="font-display text-base font-semibold">
              待接受的邀请
            </h3>
            {invitations.isPending ? (
              <p className="mt-3 text-sm text-ink-muted">正在加载邀请…</p>
            ) : invitations.isError ? (
              <p className="mt-3 text-sm text-ink-muted">邀请列表加载失败。</p>
            ) : invitations.data.invitations.length === 0 ? (
              <p className="mt-3 text-sm text-ink-muted">没有待接受的邀请。</p>
            ) : (
              <ul className="mt-3 divide-y divide-line">
                {invitations.data.invitations.map((invitation) => (
                  <li
                    key={invitation.id}
                    className="flex flex-wrap items-center justify-between gap-3 py-3"
                  >
                    <div className="min-w-0">
                      <p className="truncate text-sm font-medium">
                        {invitation.email}
                      </p>
                      <p className="text-xs text-ink-muted">
                        {roleLabel(invitation.role)} · 有效期至{" "}
                        {new Date(invitation.expires_at).toLocaleDateString(
                          "zh-CN",
                        )}
                      </p>
                    </div>
                    <button
                      type="button"
                      onClick={() => revoke(invitation.id)}
                      disabled={revoking === invitation.id}
                      className="rounded-md border border-line bg-paper px-3 py-1.5 text-sm font-medium hover:border-ember disabled:opacity-60"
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
