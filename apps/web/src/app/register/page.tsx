import type { Metadata } from "next";
import { AuthShell } from "@/components/auth/auth-shell";
import { RegisterForm } from "./register-form";

export const metadata: Metadata = {
  title: "创建账号",
};

export default function RegisterPage() {
  return (
    <AuthShell
      title="发起一条接力。"
      subtitle="先创建账号，再为第一条路线建立工作区。"
      footer={
        <p>
          演示级认证：只支持邮箱和密码。第一阶段暂不包含邮箱验证和密码重置。
        </p>
      }
    >
      <RegisterForm />
    </AuthShell>
  );
}
