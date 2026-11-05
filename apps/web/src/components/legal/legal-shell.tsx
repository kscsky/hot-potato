"use client";

import Link from "next/link";
import type { ReactNode } from "react";
import { PotatoMark } from "@/components/brand/potato-mark";
import { usePublicConfig } from "@/lib/api/use-public-config";

type LegalShellProps = {
  title: string;
  subtitle: string;
  updatedAt: string;
  children: ReactNode;
};

const links = [
  { href: "/privacy", label: "隐私政策" },
  { href: "/terms", label: "服务条款" },
  { href: "/data-deletion", label: "数据删除" },
  { href: "/status", label: "状态" },
  { href: "/support", label: "支持" },
];

export function LegalShell({
  title,
  subtitle,
  updatedAt,
  children,
}: LegalShellProps) {
  const config = usePublicConfig();
  const supportEmail = config.data?.support_email;

  return (
    <div className="min-h-dvh">
      <header className="border-b border-line bg-paper-raised">
        <div className="mx-auto flex w-full max-w-4xl items-center justify-between px-5 py-4 sm:px-8">
          <Link
            href="/"
            className="flex items-center gap-2"
            aria-label="Hot Potato 首页"
          >
            <PotatoMark className="h-7 w-7" />
            <span className="font-display text-lg font-semibold">
              Hot Potato
            </span>
          </Link>
          <Link
            href="/login"
            className="text-sm font-medium text-ink-muted underline decoration-line underline-offset-4 hover:text-ink"
          >
            登录
          </Link>
        </div>
      </header>

      <main className="mx-auto w-full max-w-3xl px-5 py-10 sm:px-8">
        <p className="font-mono text-[11px] uppercase tracking-[0.16em] text-potato">
          最后更新：{updatedAt}
        </p>
        <h1 className="mt-2 font-display text-3xl font-semibold tracking-tight">
          {title}
        </h1>
        <p className="mt-2 leading-relaxed text-ink-muted">{subtitle}</p>
        <article className="legal-prose mt-8 space-y-6 text-sm leading-relaxed text-ink-muted">
          {children}
        </article>
        {supportEmail ? (
          <p className="mt-10 rounded-lg border border-line bg-paper-raised p-4 text-sm">
            联系管理员：
            <a
              className="ml-1 font-medium text-ink underline decoration-potato underline-offset-4"
              href={`mailto:${supportEmail}`}
            >
              {supportEmail}
            </a>
          </p>
        ) : null}
      </main>

      <footer className="border-t border-line">
        <div className="mx-auto flex w-full max-w-4xl flex-wrap gap-x-5 gap-y-2 px-5 py-6 text-sm text-ink-muted sm:px-8">
          {links.map((link) => (
            <Link key={link.href} href={link.href} className="hover:text-ink">
              {link.label}
            </Link>
          ))}
          <Link href="/" className="ml-auto hover:text-ink">
            返回首页
          </Link>
        </div>
      </footer>
    </div>
  );
}
