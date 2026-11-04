import type { Metadata } from "next";
import { Suspense } from "react";
import { AuthShell } from "@/components/auth/auth-shell";
import { ResetPasswordForm } from "./reset-password-form";

export const metadata: Metadata = {
  title: "重置密码",
};

export default function ResetPasswordPage() {
  return (
    <AuthShell
      title="设置新密码。"
      subtitle="链接只能使用一次。保存后，所有旧登录会立即失效。"
    >
      <Suspense
        fallback={<p className="mt-7 text-sm text-ink-muted">正在读取链接…</p>}
      >
        <ResetPasswordForm />
      </Suspense>
    </AuthShell>
  );
}
