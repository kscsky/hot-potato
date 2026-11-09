import type { Metadata } from "next";
import { AuthShell } from "@/components/auth/auth-shell";
import { ForgotPasswordForm } from "./forgot-password-form";

export const metadata: Metadata = {
  title: "忘记密码",
};

export default function ForgotPasswordPage() {
  return (
    <AuthShell
      title="找回密码。"
      subtitle="输入注册邮箱，我们会发送一个一小时有效的一次性链接。"
    >
      <ForgotPasswordForm />
    </AuthShell>
  );
}
