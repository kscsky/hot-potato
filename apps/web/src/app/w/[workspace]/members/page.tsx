"use client";

import { useQuery } from "@tanstack/react-query";
import { useParams } from "next/navigation";
import { apiFetch } from "@/lib/api/client";
import type { MembersResponse } from "@/lib/api/types";
import { roleLabel } from "@/lib/issues";

const roleStyles: Record<string, string> = {
  owner: "bg-butter text-ink",
  admin: "border border-line bg-paper text-ink",
  member: "border border-line bg-paper-raised text-ink-muted",
};

export default function MembersPage() {
  const params = useParams<{ workspace: string }>();
  const slug = params.workspace;

  const members = useQuery({
    queryKey: ["members", slug],
    queryFn: () =>
      apiFetch<MembersResponse>(
        `/api/workspaces/${encodeURIComponent(slug)}/members`,
      ),
  });

  return (
    <div>
      <p className="font-mono text-[11px] uppercase tracking-[0.16em] text-potato">
        工作区
      </p>
      <h1 className="mt-2 font-display text-3xl font-semibold tracking-tight">
        工作区里的人。
      </h1>
      <p className="mt-2 max-w-2xl leading-relaxed text-ink-muted">
        每位成员都可以在这里创建和处理任务。角色决定谁可以管理工作区、强制推进路线决策。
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
    </div>
  );
}
