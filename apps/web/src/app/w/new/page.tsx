import type { Metadata } from "next";
import { NewWorkspaceForm } from "./new-workspace-form";
import { SiteShell } from "@/components/site/site-shell";
import { Card, PageHeader } from "@/components/ui/platform";

export const metadata: Metadata = {
  title: "创建工作区",
};

export default function NewWorkspacePage() {
  return (
    <SiteShell primaryHref="/" primaryLabel="返回首页">
      <PageHeader
        title="给这块地起个名。"
        subtitle="工作区把成员、智能体和路线独立分开，互不串场。"
      />
      <Card className="mt-5 max-w-[560px]">
        <NewWorkspaceForm />
      </Card>
      <p className="mt-4 max-w-[560px] text-[13px] leading-relaxed text-ink-muted">
        你会成为这个工作区的所有者。创建后可以在工作区里邀请成员和分配角色。
      </p>
    </SiteShell>
  );
}
