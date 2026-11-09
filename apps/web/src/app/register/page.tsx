import type { Metadata } from "next";
import { AuthShell } from "@/components/auth/auth-shell";
import { RegisterForm } from "./register-form";

export const metadata: Metadata = {
  title: "创建账号",
};

export default function RegisterPage() {
  return (
    <AuthShell
      title="发起接力。"
      subtitle="一个账号，从自己的第一块工作区开始。"
    >
      <RegisterForm />
    </AuthShell>
  );
}
