import type { Metadata } from "next";
import { Suspense } from "react";
import { AuthShell } from "@/components/auth/auth-shell";
import { SSOLoginForm } from "./sso-login-form";

export const metadata: Metadata = {
  title: "企业登录",
};

export default function SSOLoginPage() {
  return (
    <AuthShell
      title="登录组织。"
      subtitle="组织启用了单点登录；用公司账号继续。"
      footer={
        <p>
          首次登录会自动加入组织默认工作区。没有 SSO
          账号？联系组织所有者，或返回普通登录。
        </p>
      }
    >
      <Suspense
        fallback={<p className="mt-7 text-sm text-ink-muted">加载中…</p>}
      >
        <SSOLoginForm />
      </Suspense>
    </AuthShell>
  );
}
