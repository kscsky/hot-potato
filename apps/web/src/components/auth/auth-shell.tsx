import Link from "next/link";
import type { ReactNode } from "react";
import { Wordmark } from "@/components/brand/potato-mark";

type AuthShellProps = {
  title: string;
  subtitle: string;
  children: ReactNode;
  footer?: ReactNode;
};

export function AuthShell({
  title,
  subtitle,
  children,
  footer,
}: AuthShellProps) {
  return (
    <main className="mx-auto flex min-h-dvh w-full max-w-5xl items-center px-5 py-10 sm:px-6">
      <div className="grid w-full overflow-hidden rounded-potato border border-line bg-paper-raised shadow-[0_24px_60px_-40px_rgba(36,23,15,0.6)] lg:grid-cols-[0.9fr_1.1fr]">
        <aside className="hidden flex-col justify-between border-r border-line bg-paper p-10 lg:flex">
          <Link href="/" aria-label="Hot Potato 首页">
            <Wordmark />
          </Link>
          <div>
            <p className="font-display text-4xl font-semibold leading-[1.08] tracking-tight">
              接住再走，
              <br />
              别让它掉。
            </p>
            <p className="mt-4 max-w-xs leading-relaxed text-ink-muted">
              人与 AI 智能体的接力工作台。一次只推一棒，上下文始终跟着走。
            </p>
          </div>
          <p className="font-mono text-[11px] uppercase tracking-[0.14em] text-ink-muted">
            同一时刻只有一棒 · 必须交接 · 停住可见
          </p>
        </aside>

        <section className="p-6 sm:p-10">
          <div className="mb-8 lg:hidden">
            <Link href="/" aria-label="Hot Potato 首页">
              <Wordmark />
            </Link>
          </div>
          <h1 className="font-display text-3xl font-semibold tracking-tight">
            {title}
          </h1>
          <p className="mt-2 leading-relaxed text-ink-muted">{subtitle}</p>
          {children}
          {footer ? (
            <div className="mt-8 border-t border-line pt-5 text-sm text-ink-muted">
              {footer}
            </div>
          ) : null}
          <p className="mt-8 text-xs text-ink-muted">
            <Link
              className="underline decoration-line underline-offset-4 hover:text-ink"
              href="/"
            >
              ← 返回 Hot Potato
            </Link>
          </p>
        </section>
      </div>
    </main>
  );
}
