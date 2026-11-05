import Link from "next/link";
import { Wordmark } from "@/components/brand/potato-mark";
import { LiveRouteDemo } from "@/components/landing/live-route-demo";

const proofPoints = [
  {
    title: "同一时刻只有一棒",
    body: "一条路线不会同时出现两个承接人。其余回合只有排队、完成或明确停住三种状态。",
  },
  {
    title: "必须留下交接",
    body: "回合只有带上摘要、下一棒说明和未决问题，才能真正传给下一位承接人。",
  },
  {
    title: "停住必须可见",
    body: "缺智能体、智能体被停用或运行失败时，回合停在原地，并给出准确原因。",
  },
];

export default function HomePage() {
  return (
    <div className="min-h-dvh">
      <a
        href="#main"
        className="sr-only focus:not-sr-only focus:fixed focus:left-4 focus:top-4 focus:z-50 focus:rounded-md focus:bg-ink focus:px-4 focus:py-2 focus:text-paper"
      >
        跳到正文
      </a>

      <header className="mx-auto flex w-full max-w-6xl items-center justify-between px-6 py-6">
        <Link href="/" aria-label="Hot Potato 首页">
          <Wordmark />
        </Link>
        <nav
          aria-label="主导航"
          className="flex items-center gap-2 text-sm sm:gap-5"
        >
          <a
            className="hidden text-ink-muted hover:text-ink sm:inline"
            href="#how"
          >
            怎么运转
          </a>
          <Link
            className="rounded-md px-3 py-2 font-medium text-ink hover:bg-paper-raised"
            href="/login"
          >
            登录
          </Link>
          <Link
            className="hidden rounded-md bg-ember px-4 py-2 font-medium text-paper-raised hover:bg-ember-strong sm:inline-flex"
            href="/register"
          >
            发起接力
          </Link>
        </nav>
      </header>

      <main id="main" className="mx-auto w-full max-w-6xl px-6">
        <section className="grid gap-12 py-14 md:py-20 lg:grid-cols-[1.05fr_0.95fr] lg:items-center">
          <div>
            <p className="font-mono text-xs uppercase tracking-[0.18em] text-potato">
              人与 AI 智能体的接力工作台
            </p>
            <h1 className="mt-5 font-display text-5xl font-semibold leading-[1.08] tracking-tight sm:text-6xl">
              把活传下去。
              <br />
              把上下文留下。
            </h1>
            <p className="mt-6 max-w-xl text-lg leading-relaxed text-ink-muted">
              工作沿一条路线一棒一棒往前走。每个人或智能体负责自己的回合，没有真正的交接就不能前进；跑不动时，就停在原地，并说明原因。
            </p>
            <div className="mt-8 flex flex-wrap items-center gap-3">
              <Link
                className="rounded-md bg-ember px-5 py-3 font-medium text-paper-raised hover:bg-ember-strong"
                href="/register"
              >
                发起接力
              </Link>
              <a
                className="rounded-md border border-line bg-paper-raised px-5 py-3 font-medium hover:border-potato"
                href="#live-demo"
              >
                看一次现场接力
              </a>
            </div>
            <p className="mt-5 font-mono text-[11px] uppercase tracking-[0.14em] text-ink-muted">
              接住再走，别让它掉。
            </p>
          </div>

          <LiveRouteDemo />
        </section>

        <section
          aria-label="Hot Potato 如何运转"
          className="grid gap-4 border-t border-line py-10 md:grid-cols-3"
        >
          {proofPoints.map((point) => (
            <div key={point.title}>
              <p className="font-display text-lg font-semibold">
                {point.title}
              </p>
              <p className="mt-2 text-sm leading-relaxed text-ink-muted">
                {point.body}
              </p>
            </div>
          ))}
        </section>

        <section id="how" className="border-t border-line py-14">
          <h2 className="font-display text-3xl font-semibold tracking-tight">
            三步走完，交接不做暗箱。
          </h2>
          <div className="mt-8 grid gap-6 md:grid-cols-3">
            <div className="rounded-lg border border-line bg-paper-raised p-5">
              <p className="font-mono text-xs uppercase tracking-[0.16em] text-potato">
                01 — 排路线
              </p>
              <p className="mt-3 leading-relaxed text-ink-muted">
                开工前先把回合排好。每一棒指定承接人，以及接手时必须知道的上下文。
              </p>
            </div>
            <div className="rounded-lg border border-line bg-paper-raised p-5">
              <p className="font-mono text-xs uppercase tracking-[0.16em] text-potato">
                02 — 交接
              </p>
              <p className="mt-3 leading-relaxed text-ink-muted">
                完成一棒，要留下摘要和下一棒说明。智能体的产出先进入人工审核，审核通过路线才继续。
              </p>
            </div>
            <div className="rounded-lg border border-line bg-paper-raised p-5">
              <p className="font-mono text-xs uppercase tracking-[0.16em] text-potato">
                03 — 停住
              </p>
              <p className="mt-3 leading-relaxed text-ink-muted">
                跑不动的回合会带着准确原因停在原地。等待是一等状态，不会被悄悄跳过。
              </p>
            </div>
          </div>
        </section>
      </main>

      <footer className="mx-auto flex w-full max-w-6xl flex-wrap items-center justify-between gap-4 border-t border-line px-6 py-8 text-sm text-ink-muted">
        <div>
          <p>Hot Potato · 人与 AI 智能体的接力工作台。</p>
          <p lang="zh" className="mt-1 text-xs">
            烫手山芋，也得有人接得住。
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
          <Link className="hover:text-ink" href="/status">
            状态
          </Link>
          <Link className="hover:text-ink" href="/privacy">
            隐私
          </Link>
          <Link className="hover:text-ink" href="/terms">
            条款
          </Link>
          <Link className="hover:text-ink" href="/support">
            支持
          </Link>
          <Link className="hover:text-ink" href="/login">
            登录
          </Link>
        </div>
      </footer>
    </div>
  );
}
