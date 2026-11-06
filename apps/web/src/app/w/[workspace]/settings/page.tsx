"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useMe } from "@/lib/auth/use-me";
import { roleLabel } from "@/lib/issues";
import { inputClass } from "@/components/ui/form";

export default function SettingsPage() {
  const params = useParams<{ workspace: string }>();
  const me = useMe();
  const membership = me.data?.memberships.find(
    (item) => item.workspace_slug === params.workspace,
  );
  const isViewer = membership?.role === "viewer";

  return (
    <div className="hp-rise">
      <div className="flex flex-wrap items-end justify-between gap-6">
        <div>
          <h1 className="max-w-[900px] overflow-hidden font-display text-[clamp(36px,4vw,52px)] font-medium leading-[1.08] tracking-[-0.045em]">
            <span className="hp-title-reveal">工作区设置。</span>
          </h1>
          <p className="mt-3.5 max-w-[680px] text-base leading-[1.65] text-ink-muted">
            名称、标识和入口。
          </p>
        </div>
      </div>

      {isViewer ? (
        <div className="mt-5 flex items-start gap-2.5 rounded-[12px] bg-warning-soft px-4 py-3 text-sm leading-relaxed text-[#664c25]">
          <span aria-hidden="true" className="font-semibold">
            !
          </span>
          <span>
            <strong>你是观察者，设置对你只读。</strong>{" "}
            可以查看工作区信息；修改名称或删除工作区需要所有者权限。
          </span>
        </div>
      ) : null}

      <div className="mt-5 grid gap-4 lg:grid-cols-[minmax(0,1fr)_330px]">
        <section className="rounded-[18px] bg-paper-raised p-5">
          <div className="flex items-center justify-between gap-3">
            <h2 className="text-base font-semibold">基本信息</h2>
            <span className="text-[13px] text-ink-muted">WORKSPACE</span>
          </div>
          <div className="mt-4 grid gap-4 sm:grid-cols-2">
            <div>
              <label
                htmlFor="workspace-name"
                className="block text-[13px] font-semibold"
              >
                工作区名称
              </label>
              <input
                id="workspace-name"
                value={membership?.workspace_name ?? params.workspace}
                readOnly
                className={inputClass}
              />
            </div>
            <div>
              <label
                htmlFor="workspace-slug"
                className="block text-[13px] font-semibold"
              >
                URL 标识
              </label>
              <input
                id="workspace-slug"
                value={params.workspace}
                readOnly
                className={inputClass}
              />
            </div>
            <div>
              <label
                htmlFor="workspace-role"
                className="block text-[13px] font-semibold"
              >
                你的角色
              </label>
              <input
                id="workspace-role"
                value={roleLabel(membership?.role)}
                readOnly
                className={inputClass}
              />
            </div>
          </div>
          <p className="mt-4 text-[13px] leading-relaxed text-ink-muted">
            工作区名称修改与删除目前需要服务端接口；当前版本只读。成员和邀请请前往成员页管理。
          </p>
        </section>

        <aside className="flex flex-col gap-3">
          <section className="rounded-[18px] bg-paper-raised p-5">
            <h2 className="text-base font-semibold">入口</h2>
            <div className="mt-3 h-1.5 rounded-full bg-paper-deep" />
            <div className="mt-2">
              <Link
                href={`/w/${params.workspace}/members`}
                className="flex items-center justify-between gap-3 border-b border-line py-2.5 text-[13px] hover:text-ember-strong"
              >
                <span className="text-ink-muted">成员与邀请</span>
                <span>查看 →</span>
              </Link>
              <Link
                href={`/w/${params.workspace}/integrations`}
                className="flex items-center justify-between gap-3 border-b border-line py-2.5 text-[13px] hover:text-ember-strong"
              >
                <span className="text-ink-muted">出站通知</span>
                <span>查看 →</span>
              </Link>
              <Link
                href={`/w/${params.workspace}/runtimes`}
                className="flex items-center justify-between gap-3 border-b border-line py-2.5 text-[13px] hover:text-ember-strong"
              >
                <span className="text-ink-muted">运行时</span>
                <span>查看 →</span>
              </Link>
              <Link
                href={`/w/${params.workspace}/repositories`}
                className="flex items-center justify-between gap-3 py-2.5 text-[13px] hover:text-ember-strong"
              >
                <span className="text-ink-muted">仓库</span>
                <span>查看 →</span>
              </Link>
            </div>
          </section>

          <section className="rounded-[18px] bg-paper-raised p-5">
            <h2 className="text-base font-semibold">危险区域</h2>
            <div className="mt-3 h-1.5 rounded-full bg-paper-deep" />
            <p className="mt-3 text-[13px] leading-relaxed text-ink-muted">
              删除工作区会让所有任务、运行和产物不可恢复。该操作的服务端接口尚未开放。
            </p>
            <button
              type="button"
              disabled
              className="mt-3 inline-flex min-h-[42px] items-center justify-center rounded-[10px] bg-danger-soft px-4 py-2.5 text-sm font-semibold text-danger opacity-45"
            >
              删除工作区
            </button>
          </section>
        </aside>
      </div>
    </div>
  );
}
