import type { Metadata } from "next";
import { Suspense } from "react";
import { AuthShell } from "@/components/auth/auth-shell";
import { VerifyEmailClient } from "./verify-email-client";

export const metadata: Metadata = {
  title: "验证邮箱",
};

export default function VerifyEmailPage() {
  return (
    <AuthShell
      title="验证邮箱。"
      subtitle="打开邮件里的一次性链接，确认这个邮箱属于你。"
    >
      <Suspense
        fallback={<p className="mt-7 text-sm text-ink-muted">正在读取链接…</p>}
      >
        <VerifyEmailClient />
      </Suspense>
    </AuthShell>
  );
}
