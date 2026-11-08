import type { Metadata } from "next";
import { Suspense } from "react";
import { PotatoMark } from "@/components/brand/potato-mark";
import { DeviceLoginForm } from "@/components/clients/device-login-form";

export const metadata: Metadata = { title: "登录桌面端" };

export default function DesktopLoginPage() {
  return (
    <div className="flex min-h-dvh items-center justify-center bg-slate px-4 py-8">
      <div className="w-full max-w-[880px] overflow-hidden rounded-[14px] bg-paper-raised shadow-[0_30px_90px_rgba(0,0,0,0.35)]">
        <div className="flex items-center gap-2 border-b border-line bg-paper px-4 py-3">
          <span className="h-2.5 w-2.5 rounded-full bg-[#e47a71]" />
          <span className="h-2.5 w-2.5 rounded-full bg-butter" />
          <span className="h-2.5 w-2.5 rounded-full bg-[#55ad88]" />
          <span className="ml-3 text-[11px] font-semibold text-ink-muted">
            Hot Potato · Desktop
          </span>
        </div>
        <div className="grid md:grid-cols-[1fr_360px]">
          <div className="flex flex-col justify-between border-r border-line bg-teal-soft/50 p-8">
            <div>
              <PotatoMark className="h-10 w-10" />
              <h1 className="mt-6 max-w-[360px] font-display text-[38px] font-medium leading-[1.06] tracking-[-0.045em]">
                登录桌面端。
              </h1>
              <p className="mt-3 max-w-[340px] text-sm leading-relaxed text-ink-muted">
                桌面端复用同一套工作区权限。登录后可以审批、看日志、管理本机
                daemon；不会额外保存密码。
              </p>
            </div>
            <ul className="mt-8 space-y-2 text-[12px] text-ink-muted">
              <li>· 单实例缓存，崩溃后自动恢复</li>
              <li>· Runtime token 只存系统钥匙串</li>
              <li>· 更新与崩溃提示留在客户端</li>
            </ul>
          </div>
          <div className="p-7">
            <h2 className="text-lg font-semibold">输入账号</h2>
            <p className="mt-1 text-[12px] text-ink-muted">
              使用工作区账号登录；没有账号可以先创建。
            </p>
            <Suspense
              fallback={<p className="mt-6 text-sm text-ink-muted">加载中…</p>}
            >
              <DeviceLoginForm next="/desktop" />
            </Suspense>
          </div>
        </div>
      </div>
    </div>
  );
}
