import Link from "next/link";
import type { ReactNode } from "react";
import { RelayMark } from "@/components/brand/relay-mark";

type SiteShellProps = {
  children: ReactNode;
  primaryHref?: string;
  primaryLabel?: string;
};

export function SiteShell({
  children,
  primaryHref = "/login",
  primaryLabel = "登录",
}: SiteShellProps) {
  return (
    <div className="product-theme min-h-dvh bg-paper text-ink">
      <a
        href="#main"
        className="sr-only focus:not-sr-only focus:fixed focus:left-4 focus:top-4 focus:z-50 focus:rounded-[10px] focus:bg-slate focus:px-4 focus:py-2 focus:text-white"
      >
        跳到正文
      </a>

      <header className="mx-auto flex w-full max-w-[1080px] items-center justify-between gap-4 px-5 py-[18px] sm:px-6">
        <Link
          href="/"
          aria-label="Hot Potato 首页"
          className="inline-flex min-w-0 items-center gap-2.5"
        >
          <RelayMark className="h-10 w-10 shrink-0" />
          <span className="font-display text-base font-semibold tracking-tight">
            Hot Potato
          </span>
        </Link>
        <nav
          aria-label="站点"
          className="flex items-center gap-4 text-sm max-sm:gap-3"
        >
          <Link
            href="/"
            className="hidden text-ink-muted hover:text-ink sm:inline"
          >
            首页
          </Link>
          <Link href="/status" className="text-ink-muted hover:text-ink">
            状态
          </Link>
          <Link href="/support" className="text-ink-muted hover:text-ink">
            支持
          </Link>
          <Link href={primaryHref} className="font-semibold text-ink">
            {primaryLabel}
          </Link>
        </nav>
      </header>

      <main
        id="main"
        className="mx-auto w-full max-w-[760px] px-5 pb-[120px] pt-10 sm:px-6"
      >
        {children}
      </main>
    </div>
  );
}
