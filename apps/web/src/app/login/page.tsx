import type { Metadata } from "next";
import { Suspense } from "react";
import { AuthShell } from "@/components/auth/auth-shell";
import { LoginForm } from "./login-form";

export const metadata: Metadata = {
  title: "登录",
};

export default function LoginPage() {
  return (
    <AuthShell title="接住这颗土豆。" subtitle="登录后，看看哪一棒正在等你。">
      <Suspense
        fallback={<p className="mt-7 text-sm text-ink-muted">加载中…</p>}
      >
        <LoginForm />
      </Suspense>
    </AuthShell>
  );
}
