import type { Metadata } from "next";
import { AuthShell } from "@/components/auth/auth-shell";
import { NewWorkspaceForm } from "./new-workspace-form";

export const metadata: Metadata = {
  title: "创建工作区",
};

export default function NewWorkspacePage() {
  return (
    <AuthShell
      title="给这块地起个名。"
      subtitle="工作区把成员、智能体和路线独立分开，互不串场。"
      footer={
        <p>
          你会成为这个工作区的所有者。成员邀请和角色管理会在接力闭环跑通后补齐。
        </p>
      }
    >
      <NewWorkspaceForm />
    </AuthShell>
  );
}
