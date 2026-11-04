import type { Metadata } from "next";
import { Suspense } from "react";
import { AuthShell } from "@/components/auth/auth-shell";
import { AcceptInvitationClient } from "./accept-invitation-client";

export const metadata: Metadata = {
  title: "接受邀请",
};

export default function AcceptInvitationPage() {
  return (
    <AuthShell
      title="加入工作区。"
      subtitle="接受邀请后，这条路线就会出现在你的工作区列表里。"
    >
      <Suspense
        fallback={<p className="mt-7 text-sm text-ink-muted">正在读取邀请…</p>}
      >
        <AcceptInvitationClient />
      </Suspense>
    </AuthShell>
  );
}
