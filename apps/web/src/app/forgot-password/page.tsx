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
      footer={
        <p>
          想起来了？{" "}
          <a
            className="font-medium text-ink underline decoration-line underline-offset-4 hover:decoration-potato"
            href="/login"
          >
            返回登录
          </a>
        </p>
      }
    >
      <ForgotPasswordForm />
    </AuthShell>
  );
}
