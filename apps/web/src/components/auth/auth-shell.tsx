import Link from "next/link";
import type { ReactNode } from "react";
import { RelayMark } from "@/components/brand/relay-mark";
import { Pill } from "@/components/ui/platform";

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
    <main className="product-theme flex min-h-dvh items-center justify-center bg-paper-deep px-5 py-7 text-ink sm:px-6">
      <div className="hp-rise grid w-full max-w-[960px] overflow-hidden rounded-[24px] bg-paper-raised min-[860px]:grid-cols-[minmax(0,0.92fr)_minmax(0,1.08fr)]">
        <aside className="hidden flex-col justify-between gap-7 bg-slate p-8 text-[#eef5f5] min-[860px]:flex min-[860px]:p-10">
          <Link
            href="/"
            aria-label="Hot Potato 首页"
            className="inline-flex w-fit items-center gap-2.5"
          >
            <RelayMark className="h-10 w-10 shrink-0" />
            <span className="font-display text-base font-semibold tracking-tight text-white">
              Hot Potato
            </span>
          </Link>

          <div>
            <p className="text-[30px] font-medium leading-[1.18] tracking-[-0.04em]">
              一棒接一棒，
              <br />
              事事有交代。
            </p>
            <div className="mt-[22px] rounded-[12px] bg-slate-raised px-4 py-3.5 text-[13px]">
              <strong className="block text-sm font-semibold">
                HP-142 · 把发布流程迁到自动接力
              </strong>
              <p className="mt-1 leading-[1.55] text-[#b7c8cd]">
                第 3 棒 · 拿铁已交付，12 项检查全部通过，正等陈默批准。
              </p>
              <Pill tone="warn" className="mt-2.5">
                待审核 · 轮到陈默
              </Pill>
            </div>
          </div>

          <div className="grid gap-2 text-[13px] text-[#b7c8cd]">
            <span className="flex items-center gap-2">
              <span
                aria-hidden="true"
                className="h-[7px] w-[7px] shrink-0 rounded-full bg-[#55ad88]"
              />
              同一时刻只有一棒在推进
            </span>
            <span className="flex items-center gap-2">
              <span
                aria-hidden="true"
                className="h-[7px] w-[7px] shrink-0 rounded-full bg-[#55ad88]"
              />
              每棒必须带着上下文交接
            </span>
            <span className="flex items-center gap-2">
              <span
                aria-hidden="true"
                className="h-[7px] w-[7px] shrink-0 rounded-full bg-butter"
              />
              停住的原因永远可见
            </span>
          </div>
        </aside>

        <section className="p-7 sm:p-10 min-[860px]:p-11">
          <h1 className="font-display text-[clamp(28px,3vw,38px)] font-medium leading-[1.08] tracking-[-0.045em]">
            {title}
          </h1>
          <p className="mt-2.5 leading-relaxed text-ink-muted">{subtitle}</p>
          {children}
          {footer ? (
            <div className="mt-8 border-t border-line pt-5 text-sm text-ink-muted">
              {footer}
            </div>
          ) : null}
        </section>
      </div>
    </main>
  );
}
