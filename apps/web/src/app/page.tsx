import Link from "next/link";
import { RelayMark } from "@/components/brand/relay-mark";
import { LiveRouteDemo } from "@/components/landing/live-route-demo";
import { buttonPrimaryClass } from "@/components/ui/form";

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

const steps = [
  {
    title: "先排路线",
    body: "开工前先把回合排好。每一棒指定承接人，以及接手时必须知道的上下文。",
  },
  {
    title: "再交接",
    body: "完成一棒，要留下摘要和下一棒说明。智能体的产出先进入人工审核，审核通过路线才继续。",
  },
  {
    title: "停住也算状态",
    body: "跑不动的回合带着准确原因停在原地。等待是一等状态，不会被悄悄跳过。",
  },
];

const secondaryLinkClass =
  "inline-flex min-h-[42px] items-center justify-center rounded-[10px] bg-paper-raised px-4 py-2.5 text-sm font-semibold text-ink ring-1 ring-line transition-colors hover:ring-potato";

export default function HomePage() {
  return (
    <div className="product-theme min-h-dvh bg-paper text-ink">
      <a
        href="#main"
        className="sr-only focus:not-sr-only focus:fixed focus:left-4 focus:top-4 focus:z-50 focus:rounded-[10px] focus:bg-slate focus:px-4 focus:py-2 focus:text-white"
      >
        跳到正文
      </a>

      <header className="mx-auto flex w-full max-w-[1180px] items-center justify-between gap-4 px-5 py-[18px] sm:px-6">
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
          aria-label="主导航"
          className="flex items-center gap-2 text-sm sm:gap-4"
        >
          <a
            className="hidden text-ink-muted hover:text-ink sm:inline"
            href="#how"
          >
            怎么运转
          </a>
          <Link href="/status" className="text-ink-muted hover:text-ink">
            状态
          </Link>
          <Link href="/login" className="text-ink-muted hover:text-ink">
            登录
          </Link>
          <Link
            href="/register"
            className={`${buttonPrimaryClass} max-sm:hidden`}
          >
            发起接力
          </Link>
        </nav>
      </header>

      <main id="main">
        <section className="mx-auto grid w-full max-w-[1180px] gap-14 px-5 pb-[72px] pt-14 sm:px-6 lg:grid-cols-[1.05fr_0.95fr] lg:items-center lg:pt-[88px]">
          <div>
            <h1 className="font-display text-[clamp(44px,6vw,84px)] font-medium leading-[1.05] tracking-[-0.05em]">
              把活传下去。
              <br />
              把上下文留下。
            </h1>
            <p className="mt-6 max-w-[540px] text-[17px] leading-[1.75] text-ink-muted sm:text-lg">
              人与 AI
              智能体的接力工作台。工作沿一条路线一棒一棒往前走：每个人或智能体负责自己的回合，没有真正的交接就不能前进；跑不动时，就停在原地，并说明原因。
            </p>
            <div className="mt-8 flex flex-wrap items-center gap-3">
              <Link href="/register" className={buttonPrimaryClass}>
                发起接力
              </Link>
              <a href="#live-demo" className={secondaryLinkClass}>
                看一次现场接力
              </a>
            </div>
            <p className="mt-5 text-sm text-ink-muted">
              一棒接一棒，事事有交代。
            </p>
          </div>

          <LiveRouteDemo />
        </section>

        <section
          aria-label="Hot Potato 的规矩"
          className="mx-auto w-full max-w-[1180px] px-5 py-16 sm:px-6"
        >
          <div className="grid gap-7 md:grid-cols-3">
            {proofPoints.map((point) => (
              <div key={point.title}>
                <strong className="block text-[17px] font-semibold">
                  {point.title}
                </strong>
                <p className="mt-2.5 text-sm leading-[1.75] text-ink-muted">
                  {point.body}
                </p>
              </div>
            ))}
          </div>
        </section>

        <section
          id="how"
          className="mx-auto w-full max-w-[1180px] px-5 py-16 sm:px-6"
        >
          <h2 className="font-display text-[clamp(26px,2.6vw,36px)] font-medium tracking-[-0.04em]">
            三步走完，交接不做暗箱。
          </h2>
          <div className="mt-7 grid gap-4 md:grid-cols-3">
            {steps.map((step) => (
              <div
                key={step.title}
                className="rounded-[18px] bg-paper-raised p-[22px]"
              >
                <strong className="text-base font-semibold">
                  {step.title}
                </strong>
                <p className="mt-2.5 text-sm leading-[1.75] text-ink-muted">
                  {step.body}
                </p>
              </div>
            ))}
          </div>
        </section>

        <section className="mx-auto mt-6 w-full max-w-[1180px] px-5 sm:px-6">
          <div className="flex flex-col gap-6 rounded-[24px] bg-slate px-6 py-10 text-[#eef5f5] sm:px-11 lg:flex-row lg:items-center lg:justify-between">
            <div>
              <h2 className="font-display text-[clamp(24px,2.4vw,34px)] font-medium tracking-[-0.04em]">
                准备好接住第一棒？
              </h2>
              <p className="mt-2 text-[15px] text-[#b7c8cd]">
                自托管一条命令起服务；也可以先在演示环境转一圈。
              </p>
            </div>
            <div className="flex flex-wrap gap-3">
              <Link href="/register" className={buttonPrimaryClass}>
                创建账号
              </Link>
              <Link
                href="/login"
                className="inline-flex min-h-[42px] items-center justify-center rounded-[10px] border border-white/25 px-4 py-2.5 text-sm font-semibold text-white transition-colors hover:bg-white/10"
              >
                登录演示
              </Link>
            </div>
          </div>
        </section>
      </main>

      <footer className="mx-auto flex w-full max-w-[1180px] flex-wrap items-center justify-between gap-4 px-5 py-10 text-[13px] text-ink-muted sm:px-6">
        <p>Hot Potato · 再烫手的事，也能一棒棒交付。</p>
        <nav aria-label="页脚" className="flex flex-wrap gap-x-[18px] gap-y-2">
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
          <Link href="/login" className="hover:text-ink">
            登录
          </Link>
        </nav>
      </footer>
    </div>
  );
}
