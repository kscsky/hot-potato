import Link from "next/link";
import { PotatoMark } from "@/components/brand/potato-mark";

const commands = [
  { command: "hp login", copy: "通过设备码登录当前工作区" },
  { command: "hp inbox", copy: "查看轮到我审核或失败的回合" },
  { command: "hp issues", copy: "列出任务与当前状态" },
  { command: "hp issue show HP-142", copy: "查看路线、交接包和评论" },
  { command: "hp issue new", copy: "在终端里排一条接力路线" },
  { command: "hp turn approve HP-142", copy: "批准当前交接包并推进" },
  { command: "hp logs HP-142", copy: "跟随当前运行的日志" },
  { command: "hp chat", copy: "直接和智能体对话" },
];

export default function CLIDocsPage() {
  return (
    <div className="product-theme min-h-dvh bg-paper text-ink">
      <header className="border-b border-line bg-paper-raised">
        <div className="mx-auto flex w-full max-w-4xl items-center justify-between gap-3 px-5 py-4 sm:px-8">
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
          <div className="flex items-center gap-4 text-sm">
            <Link
              href="/cli/authorize"
              className="text-ink-muted hover:text-ink"
            >
              设备授权
            </Link>
            <Link
              href="/account/tokens"
              className="text-ink-muted hover:text-ink"
            >
              个人令牌
            </Link>
          </div>
        </div>
      </header>

      <main className="mx-auto w-full max-w-4xl px-5 py-10 sm:px-8">
        <p className="text-[11px] font-semibold uppercase tracking-[0.16em] text-ember-strong">
          CLI
        </p>
        <h1 className="mt-2 max-w-[760px] overflow-hidden font-display text-[clamp(38px,6vw,60px)] font-medium leading-[1.04] tracking-[-0.045em]">
          <span className="hp-title-reveal">在终端里用。</span>
        </h1>
        <p className="mt-4 max-w-[660px] text-base leading-[1.7] text-ink-muted">
          CLI 只走公开 API，token
          存在本机配置目录（0600）。它不直接接触运行时或代码，所有动作仍然按工作区权限执行。
        </p>

        <section className="mt-8 rounded-[18px] bg-paper-raised p-5">
          <h2 className="text-lg font-semibold">安装</h2>
          <pre className="mt-3 overflow-x-auto rounded-[12px] bg-slate p-4 text-[13px] text-[#dce9eb]">
            <code>{`# 从仓库构建
go install ./services/cli/cmd/hp

# 或者使用发布包
brew install hotpotato/tap/hp`}</code>
          </pre>
        </section>

        <section className="mt-5 rounded-[18px] bg-paper-raised p-5">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <h2 className="text-lg font-semibold">登录</h2>
            <Link
              href="/cli/authorize"
              className="text-sm font-semibold text-ember-strong"
            >
              打开设备授权页 →
            </Link>
          </div>
          <p className="mt-2 text-sm leading-relaxed text-ink-muted">
            运行{" "}
            <code className="rounded bg-paper-deep px-1.5 py-0.5 font-mono text-[12px]">
              hp login
            </code>
            ，终端会显示一个设备码；在浏览器确认后，CLI 自动换取访问令牌。
          </p>
          <pre className="mt-3 overflow-x-auto rounded-[12px] bg-slate p-4 text-[13px] text-[#dce9eb]">
            <code>{`$ hp login
打开 http://localhost:3000/cli/authorize
设备码：ABCD-EFGH
等待确认… ✓ 已登录 /w/spud-lab`}</code>
          </pre>
        </section>

        <section className="mt-5 rounded-[18px] bg-paper-raised p-5">
          <h2 className="text-lg font-semibold">常用命令</h2>
          <div className="mt-3 divide-y divide-line">
            {commands.map((item) => (
              <div
                key={item.command}
                className="flex flex-wrap items-baseline gap-3 py-3"
              >
                <code className="min-w-[240px] font-mono text-[13px] font-semibold">
                  {item.command}
                </code>
                <span className="text-[13px] text-ink-muted">{item.copy}</span>
              </div>
            ))}
          </div>
        </section>

        <section className="mt-5 rounded-[18px] bg-warning-soft p-5 text-[13px] leading-relaxed text-warning-ink">
          <p className="font-semibold">安全边界</p>
          <p className="mt-1">
            CLI 不需要 Runtime token，也不能直接启停 daemon。Runtime token
            只存在 daemon 机器的系统钥匙串或本地配置里；需要排障时请在 daemon
            机器人上运行 doctor。
          </p>
        </section>
      </main>
    </div>
  );
}
