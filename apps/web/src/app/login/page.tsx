import type { Metadata } from "next";
import { Suspense } from "react";
import { AuthShell } from "@/components/auth/auth-shell";
import { LoginForm } from "./login-form";

export const metadata: Metadata = {
  title: "登录",
};

export default function LoginPage() {
  return (
    <AuthShell
      title="接住这颗土豆。"
      subtitle="登录后，看看哪一棒正在等你。"
      footer={
        <p>
          Hot Potato 是演示工作区。智能体回合以模拟模式运行，并等待你的审核。
        </p>
      }
    >
      <Suspense
        fallback={<p className="mt-7 text-sm text-ink-muted">加载中…</p>}
      >
        <LoginForm />
      </Suspense>
    </AuthShell>
  );
}
