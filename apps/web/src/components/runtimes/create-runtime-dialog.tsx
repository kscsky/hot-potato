"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { API_BASE_URL, ApiError, apiFetch } from "@/lib/api/client";
import type { CreateRuntimeResponse } from "@/lib/api/types";
import {
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
  inputClass,
} from "@/components/ui/form";

type CreateRuntimeDialogProps = {
  slug: string;
  open: boolean;
  onClose: () => void;
};

export function CreateRuntimeDialog({
  slug,
  open,
  onClose,
}: CreateRuntimeDialogProps) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const queryClient = useQueryClient();
  const [name, setName] = useState("");
  const [created, setCreated] = useState<CreateRuntimeResponse | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [pending, setPending] = useState(false);
  const [copied, setCopied] = useState<"token" | "command" | null>(null);

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;
    if (open && !dialog.open) dialog.showModal();
    if (!open && dialog.open) dialog.close();
  }, [open]);

  function reset() {
    setName("");
    setCreated(null);
    setError(null);
    setFieldErrors({});
    setCopied(null);
  }

  function close() {
    if (pending) return;
    reset();
    onClose();
  }

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPending(true);
    setError(null);
    setFieldErrors({});
    try {
      const response = await apiFetch<CreateRuntimeResponse>(
        `/api/workspaces/${encodeURIComponent(slug)}/runtimes`,
        { method: "POST", body: { name } },
      );
      setCreated(response);
      await queryClient.invalidateQueries({ queryKey: ["runtimes", slug] });
    } catch (err) {
      if (err instanceof ApiError) {
        setError(err.message);
        setFieldErrors(err.fields);
      } else {
        setError("出了点问题，请重试。");
      }
    } finally {
      setPending(false);
    }
  }

  const command = created
    ? `hotpotato-daemon --server ${API_BASE_URL} --token ${created.token} --adapter claude`
    : "";

  async function copy(value: string, kind: "token" | "command") {
    try {
      await navigator.clipboard.writeText(value);
      setCopied(kind);
      setTimeout(() => setCopied(null), 2000);
    } catch {
      setError("复制失败，请手动选择文本。");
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
      aria-labelledby="create-runtime-title"
      className="m-auto max-h-[90dvh] w-[min(94vw,620px)] overflow-y-auto rounded-potato border border-line bg-paper-raised p-6 text-ink backdrop:bg-ink/40"
    >
      <div className="flex items-start justify-between gap-4">
        <div>
          <h2
            id="create-runtime-title"
            className="font-display text-2xl font-semibold"
          >
            接入一台运行时
          </h2>
          <p className="mt-1 text-sm text-ink-muted">
            运行时是一台可以执行 Agent 的机器。创建后只显示一次 token。
          </p>
        </div>
        <button
          type="button"
          onClick={close}
          className="rounded-md border border-line px-2.5 py-1 text-sm text-ink-muted hover:border-potato hover:text-ink"
          aria-label="关闭对话框"
        >
          关闭
        </button>
      </div>

      {!created ? (
        <form className="mt-5 space-y-4" onSubmit={onSubmit} noValidate>
          <div>
            <label htmlFor="runtime-name" className="block text-sm font-medium">
              运行时名称
            </label>
            <input
              id="runtime-name"
              value={name}
              onChange={(event) => setName(event.target.value)}
              className={inputClass}
              placeholder="我的开发机"
              aria-invalid={fieldErrors.name ? true : undefined}
            />
            {fieldErrors.name ? (
              <p className="mt-1.5 text-sm text-danger">{fieldErrors.name}</p>
            ) : null}
          </div>
          {error ? <FormError>{error}</FormError> : null}
          <div className="flex items-center gap-2">
            <button
              type="submit"
              className={buttonPrimaryClass}
              disabled={pending}
            >
              {pending ? "创建中…" : "创建运行时"}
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
      ) : (
        <div className="mt-5 space-y-4">
          <div className="rounded-md border border-butter/70 bg-butter/15 p-4">
            <p className="font-medium">这台运行时的 token 只显示这一次。</p>
            <p className="mt-1 text-sm text-ink-muted">
              把它配置到本机 daemon。关闭对话框后无法再次查看。
            </p>
            <code className="mt-3 block break-all rounded bg-paper px-3 py-2 font-mono text-xs">
              {created.token}
            </code>
            <button
              type="button"
              onClick={() => copy(created.token, "token")}
              className="mt-2 text-sm font-medium underline decoration-line underline-offset-4 hover:text-ink"
            >
              {copied === "token" ? "已复制" : "复制 token"}
            </button>
          </div>

          <div>
            <p className="text-sm font-medium">在本机启动 daemon</p>
            <code className="mt-2 block break-all rounded bg-paper px-3 py-2 font-mono text-xs">
              {command}
            </code>
            <button
              type="button"
              onClick={() => copy(command, "command")}
              className="mt-2 text-sm font-medium underline decoration-line underline-offset-4 hover:text-ink"
            >
              {copied === "command" ? "已复制" : "复制命令"}
            </button>
            <p className="mt-2 text-xs text-ink-muted">
              需要先构建 daemon：
              <code className="ml-1 font-mono">
                cd services/daemon &amp;&amp; go build ./cmd/hotpotato-daemon
              </code>
              。默认使用 Claude Code；演示可加{" "}
              <code className="font-mono">--adapter fake</code>。
            </p>
          </div>

          <button type="button" className={buttonPrimaryClass} onClick={close}>
            知道了
          </button>
        </div>
      )}
    </dialog>
  );
}
