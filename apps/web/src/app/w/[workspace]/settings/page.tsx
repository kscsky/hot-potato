"use client";

import { useParams } from "next/navigation";
import { useMe } from "@/lib/auth/use-me";
import { roleLabel } from "@/lib/issues";

export default function SettingsPage() {
  const params = useParams<{ workspace: string }>();
  const me = useMe();
  const membership = me.data?.memberships.find(
    (item) => item.workspace_slug === params.workspace,
  );

  return (
    <div>
      <p className="font-mono text-[11px] uppercase tracking-[0.16em] text-potato">
        工作区
      </p>
      <h1 className="mt-2 font-display text-3xl font-semibold tracking-tight">
        设置，不玩惊喜。
      </h1>
      <p className="mt-2 max-w-2xl leading-relaxed text-ink-muted">
        第一阶段只保留必要设置。改名、成员管理和集成会在接力闭环稳定后补上。
      </p>

      <section className="mt-8 max-w-xl rounded-lg border border-line bg-paper-raised p-5">
        <h2 className="font-display text-lg font-semibold">当前工作区</h2>
        <dl className="mt-4 space-y-3 text-sm">
          <div className="flex items-center justify-between gap-4">
            <dt className="text-ink-muted">名称</dt>
            <dd className="font-medium">
              {membership?.workspace_name ?? params.workspace}
            </dd>
          </div>
          <div className="flex items-center justify-between gap-4">
            <dt className="text-ink-muted">URL 标识</dt>
            <dd className="font-mono text-xs">/w/{params.workspace}</dd>
          </div>
          <div className="flex items-center justify-between gap-4">
            <dt className="text-ink-muted">你的角色</dt>
            <dd className="font-mono text-xs tracking-wider">
              {roleLabel(membership?.role)}
            </dd>
          </div>
        </dl>
      </section>
    </div>
  );
}
