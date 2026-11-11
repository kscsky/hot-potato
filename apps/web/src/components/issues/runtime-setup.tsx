"use client";

import Link from "next/link";
import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { IssueDetail, Runtime } from "@/lib/api/types";
import { CopyButton, Pill } from "@/components/ui/platform";
import { buttonGhostClass, buttonPrimaryClass } from "@/components/ui/form";

const daemonCommand =
  "go run ./services/daemon/cmd/hotpotato-daemon --server <API 地址> --token <一次性 token> --adapter claude";

export function RuntimeWaitingBanner({
  slug,
  hasRuntimes,
}: {
  slug: string;
  hasRuntimes: boolean;
}) {
  return (
    <section
      aria-label="运行时停住原因"
      className="mt-4 rounded-[18px] bg-warning-soft p-5 text-warning-ink"
    >
      <div className="flex items-start gap-3">
        <span className="mt-0.5 font-semibold" aria-hidden="true">
          !
        </span>
        <div className="min-w-0 flex-1">
          <p className="text-sm font-semibold">
            {hasRuntimes
              ? "为什么停住：运行时不在线"
              : "为什么停住：工作区还没有运行时"}
          </p>
          <p className="mt-1.5 text-sm leading-relaxed">
            {hasRuntimes
              ? "智能体要跑在一台 daemon 在线的机器上。确认运行时在线，或在本机重新启动 daemon，再回到这里指派承接人。"
              : "智能体要跑在一台 daemon 在线的机器上。先创建运行时并复制一次性 token，在本机启动 daemon，再创建智能体绑定它。"}
          </p>
          <div className="mt-3 flex flex-wrap items-center gap-3">
            <Link href={`/w/${slug}/runtimes`} className={buttonPrimaryClass}>
              {hasRuntimes ? "查看运行时" : "去绑定运行时"}
            </Link>
            <a
              href="#runtime-setup-guide"
              className="text-[13px] font-semibold underline decoration-warning-ink/30 underline-offset-4 hover:decoration-warning-ink"
            >
              了解运行时
            </a>
          </div>
          <p className="mt-2.5 text-[13px] leading-relaxed">
            完成引导后回到这里指派承接人。
          </p>
        </div>
      </div>
    </section>
  );
}

export function RuntimeSetupGuide({
  slug,
  hasRuntimes,
}: {
  slug: string;
  hasRuntimes: boolean;
}) {
  return (
    <section
      id="runtime-setup-guide"
      aria-label="绑定运行时引导"
      className="mt-4 rounded-[18px] bg-paper-raised p-5"
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="text-base font-semibold">
          {hasRuntimes ? "先让一台运行时上线" : "三步让这个任务跑起来"}
        </h2>
        <span className="font-mono text-[10px] font-semibold uppercase tracking-[0.14em] text-ink-muted">
          SETUP
        </span>
      </div>

      <ol className="mt-3 divide-y divide-line">
        <li className="flex flex-wrap items-center justify-between gap-2 py-3">
          <div>
            <p className="text-sm font-semibold">
              1 · 创建运行时，复制一次性 token
            </p>
            <p className="mt-0.5 text-[13px] text-ink-muted">
              运行时 → 添加运行时 · token 只显示一次
            </p>
          </div>
          <Link href={`/w/${slug}/runtimes`} className={buttonGhostClass}>
            打开运行时
          </Link>
        </li>
        <li className="py-3">
          <p className="text-sm font-semibold">2 · 在本机启动 daemon</p>
          <p className="mt-0.5 text-[13px] text-ink-muted">
            启动后运行时卡片会显示在线
          </p>
          <pre className="mt-2.5 overflow-x-auto rounded-[10px] bg-[#14262d] p-3 text-[12px] leading-relaxed text-[#d7e4e6]">
            <code>{daemonCommand}</code>
          </pre>
          <div className="mt-2">
            <CopyButton value={daemonCommand} label="复制启动命令" />
          </div>
        </li>
        <li className="flex flex-wrap items-center justify-between gap-2 py-3">
          <div>
            <p className="text-sm font-semibold">3 · 创建智能体并绑定运行时</p>
            <p className="mt-0.5 text-[13px] text-ink-muted">
              选择刚上线的运行时和 Claude 适配器
            </p>
          </div>
          <Link href={`/w/${slug}/agents`} className={buttonGhostClass}>
            打开智能体
          </Link>
        </li>
      </ol>

      <p className="mt-2 text-[13px] leading-relaxed text-ink-muted">
        daemon 上线后回到这里，点「指派承接人」选择智能体即可自动创建
        run；实时日志会出现在下方「运行日志」页签。
      </p>
    </section>
  );
}

type RuntimePickerProps = {
  slug: string;
  detail: IssueDetail;
  turnId: string;
  runtimes: Runtime[];
  canSetDefault: boolean;
  onStarted: () => void;
};

export function RuntimePicker({
  slug,
  detail,
  turnId,
  runtimes,
  canSetDefault,
  onStarted,
}: RuntimePickerProps) {
  const queryClient = useQueryClient();
  const online = runtimes.filter((runtime) => runtime.online);
  const offline = runtimes.filter((runtime) => !runtime.online);
  const defaultRuntime = online.find((runtime) => runtime.is_default);
  const [selected, setSelected] = useState(
    defaultRuntime?.id ?? online[0]?.id ?? "",
  );
  const [starting, setStarting] = useState(false);
  const [settingDefault, setSettingDefault] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [defaultNotice, setDefaultNotice] = useState<string | null>(null);

  async function start() {
    if (!selected) return;
    setStarting(true);
    setError(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/issues/${encodeURIComponent(detail.issue.id)}/clarification/start`,
        {
          method: "POST",
          body: { turn_id: turnId, runtime_id: selected },
        },
      );
      await queryClient.invalidateQueries({
        queryKey: ["issue", slug, detail.issue.id],
      });
      await queryClient.invalidateQueries({
        queryKey: ["clarification", slug, detail.issue.id],
      });
      await queryClient.invalidateQueries({ queryKey: ["issues", slug] });
      await queryClient.invalidateQueries({ queryKey: ["runs", slug] });
      onStarted();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "启动失败，请重试。");
    }
    setStarting(false);
  }

  async function makeDefault() {
    if (!selected) return;
    setSettingDefault(true);
    setError(null);
    setDefaultNotice(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/runtimes/${encodeURIComponent(selected)}/default`,
        { method: "POST" },
      );
      await queryClient.invalidateQueries({ queryKey: ["runtimes", slug] });
      setDefaultNotice("已设为默认运行时。");
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "设置默认运行时失败。");
    }
    setSettingDefault(false);
  }

  return (
    <section
      aria-label="选择运行时"
      className="mt-4 rounded-[18px] bg-paper-raised p-5"
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="text-base font-semibold">选择一台运行时开始执行</h2>
        <span className="font-mono text-[10px] font-semibold uppercase tracking-[0.14em] text-ink-muted">
          RUNTIME
        </span>
      </div>

      <div
        role="radiogroup"
        aria-label="选择运行时"
        className="mt-3 divide-y divide-line"
      >
        {[...online, ...offline].map((runtime) => {
          const disabled = !runtime.online;
          return (
            <label
              key={runtime.id}
              className={`flex cursor-pointer items-start gap-3 py-3 ${
                disabled ? "cursor-not-allowed opacity-55" : ""
              }`}
            >
              <input
                type="radio"
                name="runtime"
                value={runtime.id}
                className="mt-1"
                checked={selected === runtime.id}
                disabled={disabled}
                onChange={() => setSelected(runtime.id)}
              />
              <span className="min-w-0 flex-1">
                <span className="flex flex-wrap items-center gap-2">
                  <strong className="text-sm font-semibold">
                    {runtime.name}
                  </strong>
                  {runtime.is_default ? <Pill tone="ok">默认</Pill> : null}
                  <span className="text-[12px] text-ink-muted">
                    {runtime.online ? "在线" : "离线"}
                  </span>
                </span>
                <span className="mt-0.5 block text-[13px] text-ink-muted">
                  {runtime.version || "未上报版本"} ·{" "}
                  {runtime.sandbox_kind === "container"
                    ? runtime.sandbox_ref || "容器沙箱"
                    : "宿主直接执行"}{" "}
                  · 已绑定 {runtime.agent_count} 个智能体
                </span>
              </span>
            </label>
          );
        })}
      </div>

      {error ? (
        <div
          role="alert"
          className="mt-3 rounded-[10px] bg-danger-soft px-3 py-2.5 text-sm text-danger"
        >
          {error}
        </div>
      ) : null}
      {defaultNotice ? (
        <div
          role="status"
          className="mt-3 rounded-[10px] bg-success-soft px-3 py-2.5 text-sm text-leaf"
        >
          {defaultNotice}
        </div>
      ) : null}

      <div className="mt-4 flex flex-wrap items-center gap-3">
        <button
          type="button"
          onClick={start}
          disabled={starting || !selected}
          className={buttonPrimaryClass}
        >
          {starting ? "正在启动…" : "开始执行"}
        </button>
        {canSetDefault && selected ? (
          <button
            type="button"
            onClick={makeDefault}
            disabled={settingDefault}
            className="text-[13px] font-semibold text-ink-muted underline decoration-line underline-offset-4 hover:text-ink"
          >
            {settingDefault ? "正在设置…" : "把所选设为默认"}
          </button>
        ) : null}
      </div>
      <p className="mt-3 text-[13px] leading-relaxed text-ink-muted">
        有默认运行时时会预选它；没有默认时需要每次手动选择。默认运行时可在「运行时」页随时更换。
      </p>
    </section>
  );
}
