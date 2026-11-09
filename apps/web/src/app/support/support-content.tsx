"use client";

import Link from "next/link";
import { SiteShell } from "@/components/site/site-shell";
import { Card, CardHead, PageHeader, Pill } from "@/components/ui/platform";
import { usePublicConfig } from "@/lib/api/use-public-config";

export function SupportContent() {
  const config = usePublicConfig();
  const supportEmail = config.data?.support_email?.trim();

  return (
    <SiteShell>
      <PageHeader
        title="支持与反馈。"
        subtitle="遇到问题、发现安全问题，或想反馈演示体验，按下面的入口联系管理员。"
      />

      {supportEmail ? (
        <p className="mt-4 text-sm text-ink-muted">
          本实例管理员：
          <a
            className="font-semibold text-ink underline decoration-line underline-offset-4 hover:text-ember-strong"
            href={`mailto:${supportEmail}`}
          >
            {supportEmail}
          </a>
        </p>
      ) : (
        <p className="mt-4 text-sm text-ink-muted">
          自部署实例由运营者管理，请联系部署你的实例的管理员。
        </p>
      )}

      <div className="mt-5 space-y-4">
        <Card>
          <CardHead
            title="安全问题"
            meta="SECURITY"
            actions={<Pill tone="warn">优先处理</Pill>}
          />
          <p className="mt-2.5 text-sm leading-relaxed text-ink-muted">
            漏洞、越权、凭据泄露：发到 {supportEmail ?? "实例管理员邮箱"}
            ，标题注明「安全事件」，请不要公开细节。 不要在邮件里附带可用的
            token、密码或生产数据。
          </p>
        </Card>

        <Card>
          <CardHead title="功能与缺陷" meta="BUG" />
          <p className="mt-2.5 text-sm leading-relaxed text-ink-muted">
            发到 {supportEmail ?? "实例管理员邮箱"}
            ，附上页面地址、发生时间和截图；能复现的步骤最有用。 有错误码或
            request_id 时一并提供。
          </p>
        </Card>

        <Card>
          <CardHead title="演示反馈" meta="DEMO" />
          <p className="mt-2.5 text-sm leading-relaxed text-ink-muted">
            演示环境的数据会被定期重置。体验上的问题或建议发到同一个邮箱，标题加「演示」即可。
          </p>
        </Card>
      </div>

      <p className="mt-5 rounded-[14px] bg-paper-raised p-4 text-sm leading-relaxed text-ink-muted">
        请不要发送密码、Runtime token、模型 API key、数据库连接串、session
        cookie 或 Authorization header。运行日志已经脱敏，截图前仍请检查。
      </p>

      <p className="mt-4 text-sm text-ink-muted">
        服务可用性看{" "}
        <Link
          className="font-semibold text-ink underline decoration-line underline-offset-4 hover:text-ember-strong"
          href="/status"
        >
          系统状态
        </Link>
        ；隐私与数据删除见{" "}
        <Link
          className="font-semibold text-ink underline decoration-line underline-offset-4 hover:text-ember-strong"
          href="/privacy"
        >
          法律文档
        </Link>
        。
      </p>
    </SiteShell>
  );
}
