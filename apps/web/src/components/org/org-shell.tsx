"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import type { ReactNode } from "react";
import { PotatoMark } from "@/components/brand/potato-mark";
import { useMe } from "@/lib/auth/use-me";

export function OrgShell({
  org,
  orgName,
  role,
  children,
}: {
  org: string;
  orgName: string;
  role?: string;
  children: ReactNode;
}) {
  const pathname = usePathname();
  const me = useMe();
  const workspace = me.data?.memberships[0];
  const tabs = [
    { href: `/orgs/${org}`, label: "概览" },
    { href: `/orgs/${org}/sso`, label: "SSO" },
    { href: `/orgs/${org}/billing`, label: "用量与账单" },
  ];
  return (
    <div className="product-theme min-h-dvh bg-paper text-ink">
      <header className="border-b border-line bg-paper-raised">
        <div className="mx-auto flex w-full max-w-6xl flex-wrap items-center justify-between gap-3 px-5 py-4 sm:px-8">
          <div className="flex min-w-0 items-center gap-3">
            <Link
              href="/orgs"
              className="flex items-center gap-2"
              aria-label="组织列表"
            >
              <PotatoMark className="h-7 w-7" />
              <span className="font-display text-lg font-semibold">
                Hot Potato
              </span>
            </Link>
            <span className="text-line">/</span>
            <span className="min-w-0 truncate text-sm font-semibold">
              {orgName}
            </span>
            {role ? (
              <span className="rounded-full bg-paper-deep px-2 py-0.5 text-[11px] font-semibold text-ink-muted">
                {role}
              </span>
            ) : null}
          </div>
          <div className="flex items-center gap-4 text-sm">
            <Link href="/orgs" className="text-ink-muted hover:text-ink">
              所有组织
            </Link>
            {workspace ? (
              <Link
                href={`/w/${workspace.workspace_slug}`}
                className="font-semibold text-ember-strong"
              >
                返回工作区
              </Link>
            ) : null}
          </div>
        </div>
        <nav
          className="mx-auto flex w-full max-w-6xl gap-1 px-5 sm:px-8"
          aria-label="组织导航"
        >
          {tabs.map((tab) => {
            const active =
              tab.href === `/orgs/${org}`
                ? pathname === tab.href
                : pathname.startsWith(tab.href);
            return (
              <Link
                key={tab.href}
                href={tab.href}
                className={`border-b-2 px-3 py-2.5 text-[13px] font-semibold ${
                  active
                    ? "border-ember text-ink"
                    : "border-transparent text-ink-muted hover:text-ink"
                }`}
              >
                {tab.label}
              </Link>
            );
          })}
        </nav>
      </header>
      <main className="hp-rise mx-auto w-full max-w-6xl px-5 py-8 sm:px-8">
        {children}
      </main>
    </div>
  );
}
