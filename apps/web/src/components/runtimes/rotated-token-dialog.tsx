"use client";

import { useEffect, useRef, useState } from "react";

type RotatedTokenDialogProps = {
  runtimeName: string;
  token: string;
  open: boolean;
  onClose: () => void;
};

export function RotatedTokenDialog({
  runtimeName,
  token,
  open,
  onClose,
}: RotatedTokenDialogProps) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;
    if (open && !dialog.open) dialog.showModal();
    if (!open && dialog.open) dialog.close();
  }, [open]);

  async function copy() {
    try {
      await navigator.clipboard.writeText(token);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {
      // The token remains selectable if clipboard access is denied.
    }
  }

  return (
    <dialog
      ref={dialogRef}
      onClose={onClose}
      onCancel={(event) => {
        event.preventDefault();
        onClose();
      }}
      aria-labelledby="rotated-token-title"
      className="m-auto max-h-[90dvh] w-[min(94vw,560px)] overflow-y-auto rounded-potato border border-line bg-paper-raised p-6 text-ink backdrop:bg-ink/40"
    >
      <h2
        id="rotated-token-title"
        className="font-display text-2xl font-semibold"
      >
        运行时 token 已轮换
      </h2>
      <p className="mt-2 text-sm leading-relaxed text-ink-muted">
        「{runtimeName}」的旧 token 已立即失效。新 token
        只显示这一次，请更新本机 daemon 配置。
      </p>
      <code className="mt-4 block break-all rounded bg-paper px-3 py-2 font-mono text-xs">
        {token}
      </code>
      <div className="mt-4 flex items-center gap-3">
        <button
          type="button"
          onClick={copy}
          className="rounded-md border border-line bg-paper px-3 py-2 text-sm font-medium hover:border-potato"
        >
          {copied ? "已复制" : "复制新 token"}
        </button>
        <button
          type="button"
          onClick={onClose}
          className="rounded-md bg-ember px-3 py-2 text-sm font-medium text-paper-raised hover:bg-ember-strong"
        >
          知道了
        </button>
      </div>
    </dialog>
  );
}
