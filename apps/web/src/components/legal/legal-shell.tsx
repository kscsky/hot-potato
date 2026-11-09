"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import type { ReactNode } from "react";
import { SiteShell } from "@/components/site/site-shell";
import { Card, PageHeader } from "@/components/ui/platform";
import { usePublicConfig } from "@/lib/api/use-public-config";

type LegalShellProps = {
  title: string;
  subtitle: string;
  updatedAt: string;
  children: ReactNode;
};

const documents = [
  { href: "/privacy", label: "隐私政策" },
  { href: "/terms", label: "服务条款" },
  { href: "/data-deletion", label: "数据删除" },
];

export function LegalShell({
  title,
  subtitle,
  updatedAt,
  children,
}: LegalShellProps) {
  const pathname = usePathname();
  const config = usePublicConfig();
  const supportEmail = config.data?.support_email;

  return (
    <SiteShell>
      <PageHeader title={title} subtitle={subtitle} />
      <nav
        aria-label="法律文档"
        className="mt-5 flex flex-wrap items-center gap-2"
      >
        {documents.map((doc) => {
          const active = pathname === doc.href;
          return (
            <Link
              key={doc.href}
              href={doc.href}
              aria-current={active ? "page" : undefined}
              className={
                active
                  ? "rounded-full bg-slate px-3 py-1.5 text-[13px] font-semibold text-white"
                  : "rounded-full bg-paper-raised px-3 py-1.5 text-[13px] font-semibold text-ink-muted hover:text-ink"
              }
            >
              {doc.label}
            </Link>
          );
        })}
        <span className="ml-auto text-[12px] text-ink-muted">
          更新于 {updatedAt}
        </span>
      </nav>
      <Card className="mt-4 legal-doc">
        <div className="space-y-6 text-sm leading-relaxed text-ink-muted">
          {children}
        </div>
      </Card>
      {supportEmail ? (
        <p className="mt-5 rounded-[14px] bg-paper-raised p-4 text-sm text-ink-muted">
          联系实例运营者：
          <a
            className="ml-1 font-semibold text-ink underline decoration-line underline-offset-4 hover:text-ember-strong"
            href={`mailto:${supportEmail}`}
          >
            {supportEmail}
          </a>
        </p>
      ) : null}
    </SiteShell>
  );
}
