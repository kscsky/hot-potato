"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { Agent } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { useMembers, useRuntimes } from "@/lib/hooks/workspace-data";
import {
  AGENT_COLORS,
  AGENT_COLOR_LABELS,
  AGENT_COLOR_NAMES,
  foregroundFor,
  type AgentColorName,
} from "@/lib/agent-colors";
import {
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
  inputClass,
  TextField,
} from "@/components/ui/form";

type CreateAgentDialogProps = {
  slug: string;
  open: boolean;
  onClose: () => void;
};

export function CreateAgentDialog({
  slug,
  open,
  onClose,
}: CreateAgentDialogProps) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const queryClient = useQueryClient();
  const runtimes = useRuntimes(slug);
  const members = useMembers(slug);
  const me = useMe();
  const [name, setName] = useState("");
  const [color, setColor] = useState<AgentColorName>("potato");
  const [runtimeID, setRuntimeID] = useState("");
  const [adapterID, setAdapterID] = useState("");
  const [ownerUserID, setOwnerUserID] = useState("");
  const [instructions, setInstructions] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [pending, setPending] = useState(false);

  const selectedRuntime = runtimes.data?.runtimes.find(
    (runtime) => runtime.id === runtimeID,
  );
  const detectedAdapters = selectedRuntime?.adapters.length
    ? selectedRuntime.adapters
    : selectedRuntime
      ? ["claude"]
      : [];
  const disabledAdapters = selectedRuntime?.disabled_adapters ?? [];
  const adapterOptions = detectedAdapters.filter(
    (id) => !disabledAdapters.includes(id),
  );
  const adapterLabels: Record<string, string> = {
    claude: "Claude Code",
    codex: "Codex CLI",
    gemini: "Gemini CLI",
    deepseek: "DeepSeek Harness",
    pi: "Pi",
    fake: "Fake",
  };

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;
    if (open && !dialog.open) dialog.showModal();
    if (!open && dialog.open) dialog.close();
  }, [open]);

  function close() {
    if (pending) return;
    setError(null);
    setFieldErrors({});
    setName("");
    setColor("potato");
    setRuntimeID("");
    setAdapterID("");
    setOwnerUserID("");
    setInstructions("");
    onClose();
  }

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPending(true);
    setError(null);
    setFieldErrors({});
    try {
      await apiFetch<Agent>(
        `/api/workspaces/${encodeURIComponent(slug)}/agents`,
        {
          method: "POST",
          body: {
            name,
            color,
            instructions,
            runtime_id: runtimeID,
            adapter_id: adapterID,
            owner_user_id: ownerUserID,
          },
        },
      );
      await queryClient.invalidateQueries({ queryKey: ["agents", slug] });
      setPending(false);
      close();
    } catch (err) {
      if (err instanceof ApiError) {
        setError(err.message);
        setFieldErrors(err.fields);
      } else {
        setError("出了点问题，请重试。");
      }
      setPending(false);
    }
  }

  return (
    <dialog
      ref={dialogRef}
      onClose={close}
      onCancel={(event) => {
        event.preventDefault();
        close();
      }}
      aria-labelledby="create-agent-title"
      className="m-auto max-h-[90dvh] w-[min(92vw,500px)] overflow-y-auto rounded-potato border border-line bg-paper-raised p-6 text-ink backdrop:bg-ink/40"
    >
      <div className="flex items-start justify-between gap-4">
        <div>
          <h2
            id="create-agent-title"
            className="font-display text-2xl font-semibold"
          >
            添加一个智能体。
          </h2>
          <p className="mt-1 text-sm text-ink-muted">
            智能体负责接力中的回合。它们是工作区队友，不是模型端点。
          </p>
        </div>
        <button
          type="button"
          onClick={close}
          className="rounded-md border border-line px-2.5 py-1 text-sm text-ink-muted hover:border-potato hover:text-ink"
          aria-label="关闭弹窗"
        >
          关闭
        </button>
      </div>

      <form className="mt-5 space-y-4" onSubmit={onSubmit} noValidate>
        <TextField
          id="agent-name"
          name="name"
          label="名称"
          value={name}
          onChange={(event) => setName(event.target.value)}
          error={fieldErrors.name}
          placeholder="订单助手"
          required
        />

        <fieldset>
          <legend className="text-sm font-medium">颜色</legend>
          <div className="mt-2 flex flex-wrap gap-3">
            {AGENT_COLOR_NAMES.map((colorName) => (
              <label key={colorName} className="cursor-pointer">
                <input
                  type="radio"
                  name="agent-color"
                  value={colorName}
                  checked={color === colorName}
                  onChange={() => setColor(colorName)}
                  className="peer sr-only"
                />
                <span
                  className="flex h-9 w-9 items-center justify-center rounded-md border-2 border-transparent ring-offset-2 ring-offset-paper-raised peer-checked:border-ink peer-focus-visible:outline peer-focus-visible:outline-2 peer-focus-visible:outline-ember"
                  style={{ backgroundColor: AGENT_COLORS[colorName] }}
                  aria-hidden="true"
                >
                  <span
                    className="font-mono text-[10px] font-medium"
                    style={{ color: foregroundFor(colorName) }}
                  >
                    {colorName.slice(0, 1).toUpperCase()}
                  </span>
                </span>
                <span className="sr-only">{AGENT_COLOR_LABELS[colorName]}</span>
              </label>
            ))}
          </div>
          {fieldErrors.color ? (
            <p className="mt-1.5 text-sm text-danger">{fieldErrors.color}</p>
          ) : null}
        </fieldset>

        <div>
          <label htmlFor="agent-runtime" className="block text-sm font-medium">
            执行方式
          </label>
          <select
            id="agent-runtime"
            value={runtimeID}
            onChange={(event) => {
              const nextID = event.target.value;
              setRuntimeID(nextID);
              const runtime = runtimes.data?.runtimes.find(
                (item) => item.id === nextID,
              );
              const detected = runtime?.adapters.length
                ? runtime.adapters
                : runtime
                  ? ["claude"]
                  : [];
              const available = detected.filter(
                (id) => !(runtime?.disabled_adapters ?? []).includes(id),
              );
              setAdapterID(available[0] ?? "");
            }}
            className={inputClass}
          >
            <option value="">Mock（仅演示）</option>
            {(runtimes.data?.runtimes ?? []).map((runtime) => (
              <option key={runtime.id} value={runtime.id}>
                {runtime.name}（{runtime.online ? "在线" : "离线"}）
              </option>
            ))}
          </select>
          {fieldErrors.runtime_id ? (
            <p className="mt-1.5 text-sm text-danger">
              {fieldErrors.runtime_id}
            </p>
          ) : (
            <p className="mt-1.5 text-xs text-ink-muted">
              绑定运行时后，由本机 daemon 执行；离线时回合会停住等待。
            </p>
          )}
        </div>

        {runtimeID ? (
          <div>
            <label
              htmlFor="agent-adapter"
              className="block text-sm font-medium"
            >
              适配器
            </label>
            <select
              id="agent-adapter"
              value={adapterID}
              onChange={(event) => setAdapterID(event.target.value)}
              className={inputClass}
            >
              {adapterOptions.length === 0 ? (
                <option value="">这个运行时没有可展示的适配器</option>
              ) : (
                adapterOptions.map((id) => (
                  <option key={id} value={id}>
                    {adapterLabels[id] ?? id}
                  </option>
                ))
              )}
            </select>
            {fieldErrors.adapter_id ? (
              <p className="mt-1.5 text-sm text-danger">
                {fieldErrors.adapter_id}
              </p>
            ) : (
              <p className="mt-1.5 text-xs text-ink-muted">
                只列出运行时探测通过且被允许展示的适配器。
              </p>
            )}
          </div>
        ) : null}

        <div>
          <label htmlFor="agent-owner" className="block text-sm font-medium">
            归属成员
          </label>
          <select
            id="agent-owner"
            value={ownerUserID}
            onChange={(event) => setOwnerUserID(event.target.value)}
            className={inputClass}
          >
            <option value="">
              我自己
              {me.data?.user.display_name
                ? `（${me.data.user.display_name}）`
                : ""}
            </option>
            {(members.data?.members ?? [])
              .filter((member) => member.user_id !== me.data?.user.id)
              .map((member) => (
                <option key={member.user_id} value={member.user_id}>
                  {member.display_name} · {member.email}
                </option>
              ))}
          </select>
          {fieldErrors.owner_user_id ? (
            <p className="mt-1.5 text-sm text-danger">
              {fieldErrors.owner_user_id}
            </p>
          ) : (
            <p className="mt-1.5 text-xs text-ink-muted">
              只有这位成员本人可以把这台智能体借给小队。
            </p>
          )}
        </div>

        <div>
          <label
            htmlFor="agent-instructions"
            className="block text-sm font-medium"
          >
            职责说明{" "}
            <span className="font-normal text-ink-muted">（可选）</span>
          </label>
          <textarea
            id="agent-instructions"
            rows={3}
            value={instructions}
            onChange={(event) => setInstructions(event.target.value)}
            className={inputClass}
            placeholder="这个智能体负责什么？"
          />
          {fieldErrors.instructions ? (
            <p className="mt-1.5 text-sm text-danger">
              {fieldErrors.instructions}
            </p>
          ) : null}
        </div>

        {error ? <FormError>{error}</FormError> : null}

        <div className="flex items-center gap-2 pt-1">
          <button
            type="submit"
            className={buttonPrimaryClass}
            disabled={pending || (runtimeID !== "" && !adapterID)}
          >
            {pending ? "正在添加…" : "确认添加"}
          </button>
          <button
            type="button"
            className={buttonSecondaryClass}
            onClick={close}
            disabled={pending}
          >
            取消
          </button>
        </div>
      </form>
    </dialog>
  );
}
