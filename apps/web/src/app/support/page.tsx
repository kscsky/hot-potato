import type { Metadata } from "next";
import Link from "next/link";
import { LegalShell } from "@/components/legal/legal-shell";

export const metadata: Metadata = {
  title: "支持",
};

export default function SupportPage() {
  return (
    <LegalShell
      title="支持与反馈"
      subtitle="遇到问题、发现安全问题，或想反馈演示体验，请按下面的模板联系管理员。"
      updatedAt="2026-11-04"
    >
      <section>
        <h2 className="font-display text-lg font-semibold text-ink">
          先联系实例运营者
        </h2>
        <p className="mt-2">
          Hot Potato
          仅面向自部署；账号、数据和执行环境由实际部署者管理。请先联系本页底部
          展示的支持邮箱，而不是仓库维护者。
        </p>
      </section>
      <section>
        <h2 className="font-display text-lg font-semibold text-ink">
          反馈模板
        </h2>
        <p className="mt-2">请尽量提供以下信息，便于快速定位：</p>
        <ul className="mt-3 list-disc space-y-1 pl-5">
          <li>发生时间与所在页面/操作</li>
          <li>错误码和请求 ID（页面提示或响应头 `X-Request-ID`）</li>
          <li>部署方式：本地开发、生产 compose 或公开演示</li>
          <li>复现步骤与预期结果</li>
          <li>相关 Issue 链接（如果适用）</li>
        </ul>
      </section>
      <section>
        <h2 className="font-display text-lg font-semibold text-ink">
          请不要发送
        </h2>
        <p className="mt-2">
          不要附带密码、Runtime token、模型 API key、数据库连接串、session
          cookie 或任何 Authorization
          header。运行日志已经脱敏，但截图前仍请检查。
        </p>
      </section>
      <section>
        <h2 className="font-display text-lg font-semibold text-ink">
          安全事件
        </h2>
        <p className="mt-2">
          如果发现凭据泄露、越权访问或执行器逃逸，请立即在运行时页面撤销 token，
          停止 daemon，并通过支持邮箱标记「安全事件」。我们会在确认后尽快回复。
        </p>
      </section>
      <section>
        <h2 className="font-display text-lg font-semibold text-ink">
          状态与文档
        </h2>
        <p className="mt-2">
          先查看{" "}
          <Link
            className="text-ink underline decoration-potato underline-offset-4"
            href="/status"
          >
            服务状态
          </Link>{" "}
          和{" "}
          <Link
            className="text-ink underline decoration-potato underline-offset-4"
            href="/terms"
          >
            服务条款
          </Link>
          。自部署问题也可以对照仓库中的 `docs/operations/`。
        </p>
      </section>
    </LegalShell>
  );
}
