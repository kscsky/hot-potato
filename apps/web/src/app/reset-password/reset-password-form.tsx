"use client";

import { useSearchParams } from "next/navigation";
import { useState, type FormEvent } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import { buttonPrimaryClass, FormError, TextField } from "@/components/ui/form";

export function ResetPasswordForm() {
  const searchParams = useSearchParams();
  const token = searchParams.get("token");
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [pending, setPending] = useState(false);
  const [done, setDone] = useState(false);

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (password !== confirm) {
      setFieldErrors({ confirm: "两次输入的密码不一致。" });
      return;
    }
    setPending(true);
    setError(null);
    setFieldErrors({});

    try {
      await apiFetch<{ ok: boolean }>("/api/auth/password/reset", {
        method: "POST",
        body: { token, password },
      });
      setDone(true);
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

  if (!token) {
    return (
      <div className="mt-7 space-y-4">
        <p className="rounded-lg border border-line bg-paper p-4 text-sm leading-relaxed text-ink-muted">
          这个页面需要邮件里的重置链接。请重新申请一次。
        </p>
        <a href="/forgot-password" className={`${buttonPrimaryClass} w-full`}>
          重新获取链接
        </a>
      </div>
    );
  }

  if (done) {
    return (
      <div className="mt-7 space-y-4">
        <p className="rounded-lg border border-line bg-paper p-4 text-sm leading-relaxed">
          密码已更新，旧登录已全部失效。请用新密码登录。
        </p>
        <a href="/login" className={`${buttonPrimaryClass} w-full`}>
          去登录
        </a>
      </div>
    );
  }

  return (
    <form className="mt-7 space-y-4" onSubmit={onSubmit} noValidate>
      <TextField
        id="password"
        name="password"
        type="password"
        label="新密码"
        autoComplete="new-password"
        value={password}
        onChange={(event) => setPassword(event.target.value)}
        error={fieldErrors.password}
        hint="至少 8 个字符。"
        required
      />
      <TextField
        id="confirm"
        name="confirm"
        type="password"
        label="确认新密码"
        autoComplete="new-password"
        value={confirm}
        onChange={(event) => setConfirm(event.target.value)}
        error={fieldErrors.confirm}
        required
      />

      {error ? <FormError>{error}</FormError> : null}

      <button
        type="submit"
        className={`${buttonPrimaryClass} w-full`}
        disabled={pending}
      >
        {pending ? "正在保存…" : "保存新密码"}
      </button>
    </form>
  );
}
