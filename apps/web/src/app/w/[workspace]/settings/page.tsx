"use client";

import Link from "next/link";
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
    <div className="hp-rise">
      <h1 className="max-w-[900px] overflow-hidden font-display text-[clamp(36px,4vw,52px)] font-medium leading-[1.08] tracking-[-0.045em]">
        <span className="hp-title-reveal">设置，不玩惊喜。</span>
      </h1>
      <p className="mt-3.5 max-w-[650px] text-base leading-[1.65] text-ink-muted">
        工作区成员与邀请在成员页管理；邮箱验证、数据导出和账号删除在账号设置里。
      </p>

      <section className="mt-8 max-w-xl rounded-[24px] bg-paper-raised p-6">
        <h2 className="text-lg font-semibold tracking-[-0.02em]">当前工作区</h2>
        <dl className="mt-4 space-y-3 text-[14px]">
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
        <div className="mt-5 flex flex-wrap gap-3 border-t border-line pt-4 text-sm">
          <Link
            href={`/w/${params.workspace}/members`}
            className="font-medium text-ink underline decoration-line underline-offset-4 hover:decoration-potato"
          >
            成员与邀请 →
          </Link>
          <Link
            href="/account"
            className="font-medium text-ink underline decoration-line underline-offset-4 hover:decoration-potato"
          >
            账号设置 →
          </Link>
        </div>
      </section>
    </div>
  );
}
