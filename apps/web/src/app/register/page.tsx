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
      footer={<p>注册后会发送一次性验证邮件；验证前不能创建智能体和运行时。</p>}
    >
      <RegisterForm />
    </AuthShell>
  );
}
