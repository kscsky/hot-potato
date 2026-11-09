"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { CreateRuntimeResponse } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { useRuntimeDetail } from "@/lib/hooks/platform-v2";
import {
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
  inputClass,
} from "@/components/ui/form";
import { CopyButton, PermissionNotice, Pill } from "@/components/ui/platform";
import { formatDateTime } from "@/lib/issues";

type Step = "form" | "token" | "detecting";

const knownAdapters = [
  { id: "claude", label: "Claude Code", command: "claude", args: ["-p"] },
  { id: "codex", label: "Codex CLI", command: "codex", args: [] as string[] },
  { id: "gemini", label: "Gemini CLI", command: "gemini", args: ["-p"] },
  {
    id: "deepseek",
    label: "DeepSeek Harness",
    command: "dsh",
    args: ["--profile", "headless"],
  },
  { id: "pi", label: "Pi", command: "pi", args: ["-p"] },
  { id: "fake", label: "Fake", command: "fake", args: [] as string[] },
];

const stepLabels = ["填写", "启动命令", "等待探测", "探测结果"];

export default function NewRuntimePage() {
  const params = useParams<{ workspace: string }>();
  const slug = params.workspace;
  const me = useMe();
  const queryClient = useQueryClient();
  const membership = me.data?.memberships.find(
    (item) => item.workspace_slug === slug,
  );
  const canManage =
    membership?.role === "owner" || membership?.role === "admin";

  const [step, setStep] = useState<Step>("form");
  const [name, setName] = useState("");
  const [sandbox, setSandbox] = useState<"container" | "none">("container");
  const [adapterMode, setAdapterMode] = useState<"auto" | "manual">("auto");
  const [manual, setManual] = useState<Record<string, boolean>>({
    claude: true,
    codex: true,
    gemini: true,
    deepseek: true,
    pi: true,
    fake: false,
  });
  const [created, setCreated] = useState<CreateRuntimeResponse | null>(null);
  const [creating, setCreating] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [selection, setSelection] = useState<string[] | null>(null);
  const [savingAdapters, setSavingAdapters] = useState(false);
  const [savedNotice, setSavedNotice] = useState<string | null>(null);

  const detail = useRuntimeDetail(
    slug,
    created?.runtime.id ?? null,
    step === "detecting" ? 3000 : 15_000,
  );
  const detecting = step === "detecting";
  const detected = detail.data?.adapters ?? [];
  const versions = detail.data?.adapter_versions ?? {};
  const disabledAdapters = detail.data?.disabled_adapters ?? [];
  const daemonSeen = Boolean(detail.data?.last_seen_at);
  const showDetected = detecting && daemonSeen;
  const serverURL =
    typeof window === "undefined"
      ? "https://hp.example.com"
      : window.location.origin;

  const manualIDs = Object.entries(manual)
    .filter(([, checked]) => checked)
    .map(([id]) => id);
  const adapterArg =
    adapterMode === "auto"
      ? "auto"
      : manualIDs.length === 0
        ? ""
        : `'${JSON.stringify(
            Object.fromEntries(
              manualIDs.map((id) => {
                const item = knownAdapters.find((adapter) => adapter.id === id);
                return [
                  id,
                  {
                    cli: item?.command ?? id,
                    ...(item?.args.length ? { args: item.args } : {}),
                  },
                ];
              }),
            ),
          )}'`;
  const sandboxArg = sandbox === "container" ? " --sandbox container" : "";

  function command(token: string) {
    return `hotpotato-daemon --server ${serverURL} --token ${token} --adapters ${adapterArg}${sandboxArg}`;
  }

  async function createRuntime() {
    setCreating(true);
    setError(null);
    try {
      const response = await apiFetch<CreateRuntimeResponse>(
        `/api/workspaces/${encodeURIComponent(slug)}/runtimes`,
        { method: "POST", body: { name: name.trim() } },
      );
      setCreated(response);
      setStep("token");
      await queryClient.invalidateQueries({ queryKey: ["runtimes", slug] });
    } catch (err) {
      setError(
        err instanceof ApiError ? err.message : "创建运行时失败，请重试。",
      );
    }
    setCreating(false);
  }

  function selectedForAdapter(id: string) {
    if (!detected.includes(id)) return false;
    if (selection) return selection.includes(id);
    return !disabledAdapters.includes(id);
  }

  function toggleAdapter(id: string) {
    if (!detected.includes(id)) return;
    const current =
      selection ?? detected.filter((item) => !disabledAdapters.includes(item));
    setSelection(
      current.includes(id)
        ? current.filter((item) => item !== id)
        : [...current, id],
    );
  }

  async function saveAdapterVisibility() {
    if (!created) return;
    setSavingAdapters(true);
    setError(null);
    setSavedNotice(null);
    try {
      const checked = detected.filter((id) => selectedForAdapter(id));
      const disabled = detected.filter((id) => !checked.includes(id));
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/runtimes/${encodeURIComponent(created.runtime.id)}/adapters`,
        { method: "PUT", body: { disabled_adapters: disabled } },
      );
      await queryClient.invalidateQueries({ queryKey: ["runtimes", slug] });
      await queryClient.invalidateQueries({
        queryKey: ["runtime", slug, created.runtime.id],
      });
      setSavedNotice("适配器展示已保存。");
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "保存适配器展示失败。");
    }
    setSavingAdapters(false);
  }

  if (me.isPending) {
    return <p className="text-sm text-ink-muted">正在加载…</p>;
  }

  if (!canManage) {
    return (
      <div>
        <Link
          href={`/w/${slug}/runtimes`}
          className="text-[13px] font-semibold text-ink-muted hover:text-ink"
        >
          ← 运行时
        </Link>
        <h1 className="mt-4 font-display text-[clamp(32px,3.2vw,44px)] font-medium tracking-[-0.04em]">
          接入一台新机器。
        </h1>
        <PermissionNotice>
          只有工作区所有者和管理员可以创建运行时。
        </PermissionNotice>
      </div>
    );
  }

  return (
    <div className="hp-rise">
      <Link
        href={`/w/${slug}/runtimes`}
        className="text-[13px] font-semibold text-ink-muted hover:text-ink"
      >
        ← 运行时
      </Link>

      <div className="mt-4 flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="font-display text-[clamp(32px,3.2vw,44px)] font-medium leading-[1.1] tracking-[-0.04em]">
            接入一台新机器。
          </h1>
          <p className="mt-2.5 max-w-[650px] text-base leading-[1.65] text-ink-muted">
            创建后得到一次性 token 和启动命令；daemon
            启动时会探测本机可用的适配器并随心跳上报。
          </p>
        </div>
        <ol
          aria-label="接入步骤"
          className="flex flex-wrap items-center gap-2 text-[12px]"
        >
          {stepLabels.map((label, index) => {
            const activeIndex = showDetected
              ? 3
              : step === "token"
                ? 1
                : step === "detecting"
                  ? 2
                  : 0;
            return (
              <li
                key={label}
                className={`rounded-full px-2.5 py-1 ${
                  index <= activeIndex
                    ? "bg-slate text-white"
                    : "bg-paper-raised text-ink-muted"
                }`}
              >
                {index + 1} · {label}
              </li>
            );
          })}
        </ol>
      </div>

      {error ? <FormError>{error}</FormError> : null}

      {showDetected ? (
        <DetectedStep
          slug={slug}
          runtimeID={created?.runtime.id ?? ""}
          runtimeName={created?.runtime.name ?? detail.data?.name ?? ""}
          detail={detail.data}
          detected={detected}
          versions={versions}
          selectedForAdapter={selectedForAdapter}
          toggleAdapter={toggleAdapter}
          saving={savingAdapters}
          notice={savedNotice}
          onSave={() => void saveAdapterVisibility()}
        />
      ) : detecting ? (
        <section
          className="mt-6 rounded-[18px] bg-paper-raised p-6"
          aria-busy="true"
        >
          <h2 className="font-display text-2xl font-medium tracking-[-0.03em]">
            正在等待 daemon 首次心跳。
          </h2>
          <p className="mt-2 text-sm leading-relaxed text-ink-muted">
            通常 10 秒内出现；超过 1 分钟请检查命令里的 --server
            地址能否从那台机器访问。
          </p>
          <div className="mt-5 space-y-3">
            <div className="h-3 w-2/3 animate-pulse rounded bg-paper-deep" />
            <div className="h-3 w-1/2 animate-pulse rounded bg-paper-deep" />
            <div className="h-3 w-3/5 animate-pulse rounded bg-paper-deep" />
          </div>
          <p className="mt-4 text-[13px] text-ink-muted">
            每 3 秒自动刷新
            {detail.data?.last_seen_at
              ? ` · 最近心跳 ${formatDateTime(detail.data.last_seen_at)}`
              : ""}
          </p>
          <button
            type="button"
            onClick={() => void detail.refetch()}
            className={`${buttonSecondaryClass} mt-4`}
          >
            立即刷新
          </button>
        </section>
      ) : created ? (
        <TokenStep
          created={created}
          command={command(created.token)}
          onNext={() => setStep("detecting")}
        />
      ) : (
        <FormStep
          name={name}
          setName={setName}
          sandbox={sandbox}
          setSandbox={setSandbox}
          adapterMode={adapterMode}
          setAdapterMode={setAdapterMode}
          manual={manual}
          setManual={setManual}
          command={command("<创建后生成>")}
          creating={creating}
          onSubmit={() => void createRuntime()}
        />
      )}
    </div>
  );
}

function FormStep({
  name,
  setName,
  sandbox,
  setSandbox,
  adapterMode,
  setAdapterMode,
  manual,
  setManual,
  command,
  creating,
  onSubmit,
}: {
  name: string;
  setName: (value: string) => void;
  sandbox: "container" | "none";
  setSandbox: (value: "container" | "none") => void;
  adapterMode: "auto" | "manual";
  setAdapterMode: (value: "auto" | "manual") => void;
  manual: Record<string, boolean>;
  setManual: (value: Record<string, boolean>) => void;
  command: string;
  creating: boolean;
  onSubmit: () => void;
}) {
  return (
    <div className="mt-6 grid grid-cols-[minmax(0,1fr)] gap-4 lg:grid-cols-[minmax(0,1fr)_360px]">
      <div className="space-y-4">
        <section className="rounded-[18px] bg-paper-raised p-5">
          <h2 className="text-base font-semibold">基本</h2>
          <div className="mt-4 grid gap-4 sm:grid-cols-2">
            <label className="block text-sm font-medium">
              名称
              <input
                value={name}
                onChange={(event) => setName(event.target.value)}
                placeholder="例如：本机"
                className={inputClass}
              />
              <span className="mt-1.5 block text-[13px] font-normal text-ink-muted">
                给这台机器一个好认的名字，任务日志里会显示。
              </span>
            </label>
            <label className="block text-sm font-medium">
              沙箱模式
              <select
                value={sandbox}
                onChange={(event) =>
                  setSandbox(event.target.value as "container" | "none")
                }
                className={inputClass}
              >
                <option value="container">容器 · 推荐</option>
                <option value="none">宿主直接执行</option>
              </select>
              <span className="mt-1.5 block text-[13px] font-normal text-ink-muted">
                容器模式需要本机有 Docker；宿主模式直接在你的环境里跑。
              </span>
            </label>
          </div>
        </section>

        <section className="rounded-[18px] bg-paper-raised p-5">
          <h2 className="text-base font-semibold">适配器声明</h2>
          <div className="mt-3 space-y-3">
            <label className="flex items-start gap-2.5 text-sm">
              <input
                type="radio"
                name="adapter-mode"
                checked={adapterMode === "auto"}
                onChange={() => setAdapterMode("auto")}
                className="mt-1"
              />
              <span>
                <strong className="font-semibold">自动探测 · 推荐</strong>
                <span className="mt-0.5 block text-[13px] leading-relaxed text-ink-muted">
                  daemon 启动时扫描 PATH 里可用的
                  CLI，只声明探测通过的适配器。装了多少报多少。
                </span>
              </span>
            </label>
            <label className="flex items-start gap-2.5 text-sm">
              <input
                type="radio"
                name="adapter-mode"
                checked={adapterMode === "manual"}
                onChange={() => setAdapterMode("manual")}
                className="mt-1"
              />
              <span>
                <strong className="font-semibold">手动指定</strong>
                <span className="mt-0.5 block text-[13px] leading-relaxed text-ink-muted">
                  按下面勾选生成 --adapters 参数；daemon
                  仍会逐个探测，没装的不上报。
                </span>
              </span>
            </label>
          </div>

          <div
            className={`mt-4 space-y-3 rounded-[12px] bg-paper p-4 ${
              adapterMode === "auto" ? "opacity-55" : ""
            }`}
          >
            {knownAdapters.map((item) => (
              <label key={item.id} className="flex items-start gap-2.5 text-sm">
                <input
                  type="checkbox"
                  checked={manual[item.id] ?? false}
                  disabled={adapterMode === "auto"}
                  onChange={(event) =>
                    setManual({ ...manual, [item.id]: event.target.checked })
                  }
                  className="mt-1"
                />
                <span>
                  <strong className="font-semibold">{item.label}</strong>
                  <span className="mt-0.5 block text-[13px] text-ink-muted">
                    cli: {item.command} · 版本以 daemon 探测结果为准
                  </span>
                </span>
              </label>
            ))}
          </div>
        </section>

        <button
          type="button"
          onClick={onSubmit}
          disabled={
            creating ||
            !name.trim() ||
            (adapterMode === "manual" && !Object.values(manual).some(Boolean))
          }
          className={buttonPrimaryClass}
        >
          {creating ? "正在创建…" : "创建并获取启动命令"}
        </button>
      </div>

      <section className="h-fit min-w-0 rounded-[18px] bg-paper-raised p-5">
        <h2 className="text-base font-semibold">启动命令预览</h2>
        <pre className="mt-3 min-w-0 overflow-x-auto rounded-[12px] bg-[#14262d] p-4 text-[12px] leading-relaxed text-[#d7e4e6]">
          <code>{command}</code>
        </pre>
        <p className="mt-3 text-[13px] leading-relaxed text-ink-muted">
          命令随上面的选择实时变化。token 在点「创建」后才生成，只显示一次。
        </p>
      </section>
    </div>
  );
}

function TokenStep({
  created,
  command,
  onNext,
}: {
  created: CreateRuntimeResponse;
  command: string;
  onNext: () => void;
}) {
  return (
    <div className="mt-6 space-y-4">
      <div
        role="status"
        className="rounded-[14px] bg-success-soft px-4 py-3 text-sm text-leaf"
      >
        <strong className="font-semibold">
          运行时「{created.runtime.name}」已创建。
        </strong>{" "}
        把下面的命令拿到那台机器上执行；token 只显示这一次。
      </div>
      <section className="rounded-[18px] bg-paper-raised p-5">
        <h2 className="text-base font-semibold">一次性 token</h2>
        <div className="mt-3 flex flex-wrap items-center gap-3 rounded-[10px] bg-paper p-3">
          <code className="min-w-0 flex-1 break-all font-mono text-[13px]">
            {created.token}
          </code>
          <CopyButton value={created.token} label="复制 token" />
        </div>
        <p className="mt-2.5 text-[13px] text-ink-muted">
          泄露了就回运行时页撤销，机器会立即下线。
        </p>
      </section>
      <section className="rounded-[18px] bg-paper-raised p-5">
        <h2 className="text-base font-semibold">启动命令</h2>
        <pre className="mt-3 min-w-0 overflow-x-auto rounded-[12px] bg-[#14262d] p-4 text-[12px] leading-relaxed text-[#d7e4e6]">
          <code>{command}</code>
        </pre>
        <p className="mt-3 text-[13px] leading-relaxed text-ink-muted">
          daemon
          启动时会逐个探测声明的适配器：装了的报版本号，没装的不上报，结果随第一次心跳到达。
        </p>
        <p className="mt-1.5 text-[13px] leading-relaxed text-ink-muted">
          本机自签证书或 daemon 与 Web 不在同一地址时，把 --server 换成 API
          直连地址（例如 http://127.0.0.1:18085）。
        </p>
        <div className="mt-4 flex flex-wrap items-center gap-3">
          <CopyButton value={command} label="复制命令" />
          <button type="button" onClick={onNext} className={buttonPrimaryClass}>
            下一步：查看探测结果
          </button>
        </div>
      </section>
    </div>
  );
}

function DetectedStep({
  slug,
  runtimeID,
  runtimeName,
  detail,
  detected,
  versions,
  selectedForAdapter,
  toggleAdapter,
  saving,
  notice,
  onSave,
}: {
  slug: string;
  runtimeID: string;
  runtimeName: string;
  detail: ReturnType<typeof useRuntimeDetail>["data"];
  detected: string[];
  versions: Record<string, string>;
  selectedForAdapter: (id: string) => boolean;
  toggleAdapter: (id: string) => void;
  saving: boolean;
  notice: string | null;
  onSave: () => void;
}) {
  return (
    <div className="mt-6 space-y-4">
      <div
        role="status"
        className="rounded-[14px] bg-success-soft px-4 py-3 text-sm text-leaf"
      >
        <strong className="font-semibold">
          「{runtimeName}」已上线，探测完成。
        </strong>{" "}
        探测到 {detected.length} 个可用适配器。
      </div>
      <section className="rounded-[18px] bg-paper-raised p-5">
        <h2 className="text-base font-semibold">探测结果</h2>
        {detected.length === 0 ? (
          <p className="mt-2 text-sm leading-relaxed text-ink-muted">
            daemon 没有探测到可用适配器。确认 CLI 已安装并在 PATH 中，然后重启
            daemon；运行时 {detail?.online ? "当前在线" : "当前离线"}。
          </p>
        ) : (
          <div className="mt-3 divide-y divide-line">
            {knownAdapters.map((item) => {
              const available = detected.includes(item.id);
              return (
                <label
                  key={item.id}
                  className={`flex items-start gap-3 py-3.5 ${
                    available ? "" : "opacity-55"
                  }`}
                >
                  <input
                    type="checkbox"
                    checked={available && selectedForAdapter(item.id)}
                    disabled={!available}
                    onChange={() => toggleAdapter(item.id)}
                    className="mt-1"
                  />
                  <span className="min-w-0 flex-1">
                    <span className="flex flex-wrap items-center gap-2">
                      <strong className="text-sm font-semibold">
                        {item.label}
                      </strong>
                      {available ? (
                        <Pill tone="ok">可用</Pill>
                      ) : (
                        <Pill>未声明</Pill>
                      )}
                    </span>
                    <span className="mt-0.5 block text-[13px] text-ink-muted">
                      {available
                        ? `${versions[item.id] || "版本未上报"} · daemon 已确认`
                        : "未探测到 · 需要时在运行时设置里补"}
                    </span>
                  </span>
                </label>
              );
            })}
          </div>
        )}
        <p className="mt-3 text-[13px] leading-relaxed text-ink-muted">
          取消勾选只是不在创建智能体时展示，不会改动 daemon
          的声明；下次心跳后生效。
        </p>
        {notice ? (
          <div
            role="status"
            className="mt-3 rounded-[10px] bg-success-soft px-3 py-2.5 text-sm text-leaf"
          >
            {notice}
          </div>
        ) : null}
        <div className="mt-4 flex flex-wrap items-center gap-3">
          {detected.length > 0 ? (
            <button
              type="button"
              onClick={onSave}
              disabled={saving}
              className={buttonSecondaryClass}
            >
              {saving ? "正在保存…" : "保存展示范围"}
            </button>
          ) : null}
          <Link href={`/w/${slug}/agents`} className={buttonPrimaryClass}>
            去创建智能体
          </Link>
          <Link
            href={`/w/${slug}/runtimes`}
            className="text-[13px] font-semibold text-ink-muted underline decoration-line underline-offset-4 hover:text-ink"
          >
            返回运行时
          </Link>
        </div>
        {runtimeID ? (
          <p className="mt-3 font-mono text-[11px] text-ink-muted">
            runtime {runtimeID.slice(0, 8)} ·{" "}
            {detail?.last_seen_at
              ? `最近心跳 ${formatDateTime(detail.last_seen_at)}`
              : "等待心跳"}
          </p>
        ) : null}
      </section>
    </div>
  );
}
