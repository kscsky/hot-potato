import type { Metadata } from "next";
import { Suspense } from "react";
import { PotatoMark } from "@/components/brand/potato-mark";
import { DeviceLoginForm } from "@/components/clients/device-login-form";

export const metadata: Metadata = { title: "登录移动端" };

export default function MobileLoginPage() {
  return (
    <div className="flex min-h-dvh items-center justify-center bg-slate px-3 py-6">
      <div className="w-full max-w-[390px] overflow-hidden rounded-[34px] border-[6px] border-[#0d1c22] bg-paper-raised shadow-[0_30px_80px_rgba(0,0,0,0.45)]">
        <div className="flex items-center justify-between bg-paper-raised px-6 pt-3 text-[10px] font-semibold text-ink-muted">
          <span>9:41</span>
          <span>◒ ▮▮▮</span>
        </div>
        <div className="px-6 pb-8 pt-6">
          <PotatoMark className="h-9 w-9" />
          <h1 className="mt-5 font-display text-[34px] font-medium leading-[1.06] tracking-[-0.045em]">
            随手审批。
          </h1>
          <p className="mt-2 text-[13px] leading-relaxed text-ink-muted">
            登录后看轮到你审核的回合，批准或打回；完整运行和 diff 仍在
            Web/桌面端。
          </p>
          <Suspense
            fallback={<p className="mt-6 text-sm text-ink-muted">加载中…</p>}
          >
            <DeviceLoginForm next="/mobile" />
          </Suspense>
        </div>
      </div>
    </div>
  );
}
