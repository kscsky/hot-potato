"use client";

import Link from "next/link";
import { useParams, usePathname } from "next/navigation";
import { useEffect, useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import { useMe } from "@/lib/auth/use-me";
import { PotatoMark } from "@/components/brand/potato-mark";
import { EmailVerificationBanner } from "@/components/app/email-verification-banner";

type NavItem = { href: string; label: string; exact?: boolean };

function navItems(slug: string): NavItem[] {
  return [
    { href: `/w/${slug}`, label: "总览", exact: true },
    { href: `/w/${slug}/issues`, label: "任务" },
    { href: `/w/${slug}/agents`, label: "智能体" },
    { href: `/w/${slug}/runtimes`, label: "运行时" },
    { href: `/w/${slug}/members`, label: "成员" },
    { href: `/w/${slug}/settings`, label: "设置" },
  ];
}

function isActive(pathname: string, item: NavItem) {
  return item.exact ? pathname === item.href : pathname.startsWith(item.href);
}

export function AppShell({ children }: { children: React.ReactNode }) {
  const me = useMe();
  const params = useParams<{ workspace: string }>();
  const pathname = usePathname();
  const slug = params.workspace;
  const [signingOut, setSigningOut] = useState(false);

  useEffect(() => {
    if (me.error instanceof ApiError && me.error.status === 401) {
      window.location.assign(`/login?next=${encodeURIComponent(pathname)}`);
    }
  }, [me.error, pathname]);

  if (me.isPending) {
    return (
      <div className="flex min-h-dvh items-center justify-center">
        <div className="flex items-center gap-3 text-ink-muted">
          <PotatoMark className="h-8 w-8 animate-pulse" />
          <span className="font-mono text-xs uppercase tracking-[0.16em]">
            正在接取…
          </span>
        </div>
      </div>
    );
  }

  if (
    me.isError &&
    !(me.error instanceof ApiError && me.error.status === 401)
  ) {
    return (
      <div className="mx-auto flex min-h-dvh max-w-md flex-col items-center justify-center gap-4 px-6 text-center">
        <h1 className="font-display text-2xl font-semibold">
          这颗土豆暂时够不着。
        </h1>
        <p className="text-ink-muted">无法加载登录状态，请检查 API 后重试。</p>
        <button
          type="button"
          className="rounded-md border border-line bg-paper-raised px-4 py-2 font-medium hover:border-potato"
          onClick={() => me.refetch()}
        >
          重试
        </button>
      </div>
    );
  }

  if (!me.data) {
    return null;
  }

  const membership = me.data.memberships.find(
    (item) => item.workspace_slug === slug,
  );

  if (!membership) {
    return (
      <div className="mx-auto flex min-h-dvh max-w-md flex-col items-center justify-center gap-4 px-6 text-center">
        <h1 className="font-display text-2xl font-semibold">这块地不归你。</h1>
        <p className="text-ink-muted">工作区不存在，或者你还不是它的成员。</p>
        <Link
          href="/w/new"
          className="rounded-md bg-ember px-4 py-2 font-medium text-paper-raised hover:bg-ember-strong"
        >
          创建工作区
        </Link>
      </div>
    );
  }

  const items = navItems(slug);

  async function signOut() {
    setSigningOut(true);
    try {
      await apiFetch("/api/auth/logout", { method: "POST" });
    } catch {
      // Cookies are cleared server-side when possible; still leave the app.
    }
    window.location.assign("/login");
  }

  return (
    <div className="min-h-dvh lg:grid lg:grid-cols-[16rem_1fr]">
      <a
        href="#workspace-main"
        className="sr-only focus:not-sr-only focus:fixed focus:left-4 focus:top-4 focus:z-50 focus:rounded-md focus:bg-ink focus:px-4 focus:py-2 focus:text-paper"
      >
        跳到正文
      </a>

      <aside className="hidden border-r border-line bg-paper-raised lg:sticky lg:top-0 lg:flex lg:h-dvh lg:flex-col">
        <div className="border-b border-line px-5 py-5">
          <Link
            href="/"
            aria-label="Hot Potato 首页"
            className="inline-flex items-center gap-2.5"
          >
            <PotatoMark className="h-8 w-8" />
            <span className="font-display text-xl font-semibold tracking-tight">
              Hot Potato
            </span>
          </Link>
        </div>

        <div className="border-b border-line px-5 py-4">
          <p className="font-mono text-[11px] uppercase tracking-[0.14em] text-ink-muted">
            工作区
          </p>
          <p className="mt-1 font-display text-lg font-semibold leading-tight">
            {membership.workspace_name}
          </p>
          <p className="font-mono text-[11px] text-ink-muted">/w/{slug}</p>
        </div>

        <nav aria-label="工作区" className="flex-1 px-3 py-4">
          <ul className="space-y-1">
            {items.map((item) => (
              <li key={item.href}>
                <Link
                  href={item.href}
                  aria-current={isActive(pathname, item) ? "page" : undefined}
                  className={
                    isActive(pathname, item)
                      ? "block rounded-md bg-paper px-3 py-2 font-medium text-ink"
                      : "block rounded-md px-3 py-2 text-ink-muted hover:bg-paper hover:text-ink"
                  }
                >
                  {item.label}
                </Link>
              </li>
            ))}
          </ul>
        </nav>

        <div className="border-t border-line px-5 py-4">
          <p className="text-sm font-medium">{me.data.user.display_name}</p>
          <p className="truncate text-xs text-ink-muted">
            {me.data.user.email}
          </p>
          <div className="mt-3 flex flex-wrap items-center gap-4">
            <Link
              href="/account"
              className="text-sm font-medium text-ink-muted underline decoration-line underline-offset-4 hover:text-ink"
            >
              账号设置
            </Link>
            <button
              type="button"
              onClick={signOut}
              disabled={signingOut}
              className="text-sm font-medium text-ink-muted underline decoration-line underline-offset-4 hover:text-ink disabled:opacity-60"
            >
              {signingOut ? "正在退出…" : "退出登录"}
            </button>
          </div>
          <div className="mt-3 flex flex-wrap gap-3 text-xs text-ink-muted">
            <Link href="/status" className="hover:text-ink">
              状态
            </Link>
            <Link href="/privacy" className="hover:text-ink">
              隐私
            </Link>
            <Link href="/terms" className="hover:text-ink">
              条款
            </Link>
            <Link href="/support" className="hover:text-ink">
              支持
            </Link>
          </div>
        </div>
      </aside>

      <div className="flex min-w-0 flex-col">
        <header className="border-b border-line bg-paper-raised lg:hidden">
          <div className="flex items-center justify-between px-5 py-4">
            <Link
              href="/"
              className="flex items-center gap-2"
              aria-label="Hot Potato 首页"
            >
              <PotatoMark className="h-7 w-7" />
              <span className="font-display text-lg font-semibold">
                {membership.workspace_name}
              </span>
            </Link>
            <div className="flex items-center gap-4">
              <Link
                href="/account"
                className="text-sm font-medium text-ink-muted underline decoration-line underline-offset-4 hover:text-ink"
              >
                账号
              </Link>
              <button
                type="button"
                onClick={signOut}
                disabled={signingOut}
                className="text-sm font-medium text-ink-muted underline decoration-line underline-offset-4 hover:text-ink"
              >
                退出登录
              </button>
            </div>
          </div>
          <nav aria-label="工作区" className="overflow-x-auto px-3 pb-2">
            <ul className="flex gap-1">
              {items.map((item) => (
                <li key={item.href}>
                  <Link
                    href={item.href}
                    aria-current={isActive(pathname, item) ? "page" : undefined}
                    className={
                      isActive(pathname, item)
                        ? "block whitespace-nowrap rounded-md bg-paper px-2 py-2 text-sm font-medium"
                        : "block whitespace-nowrap rounded-md px-2 py-2 text-sm text-ink-muted hover:bg-paper"
                    }
                  >
                    {item.label}
                  </Link>
                </li>
              ))}
            </ul>
          </nav>
        </header>

        <main
          id="workspace-main"
          className="mx-auto w-full max-w-5xl px-5 py-8 sm:px-8"
        >
          <EmailVerificationBanner user={me.data.user} />
          {children}
        </main>
      </div>
    </div>
  );
}
