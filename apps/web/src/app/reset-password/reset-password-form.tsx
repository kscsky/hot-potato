"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useState, type FormEvent } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import { AuthBanner } from "@/components/auth/auth-banner";
import { StatePanel } from "@/components/ui/state-panel";
import { buttonPrimaryClass, TextField } from "@/components/ui/form";

export function ResetPasswordForm() {
  const searchParams = useSearchParams();
  const token = searchParams.get("token");
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [pending, setPending] = useState(false);
  const [done, setDone] = useState(false);
  const [invalid, setInvalid] = useState(false);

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
        if (err.code === "invalid_token") {
          setInvalid(true);
        } else {
          setError(err.message);
          setFieldErrors(err.fields);
        }
      } else {
        setError("出了点问题，请重试。");
      }
      setPending(false);
    }
  }

  if (!token || invalid) {
    return (
      <StatePanel
        icon="warning"
        title="链接已失效。"
        actions={
          <Link href="/forgot-password" className={buttonPrimaryClass}>
            重新发起
          </Link>
        }
      >
        一次性链接已被使用或超过一小时。重新发起一次找回即可，旧密码在设置成功前一直有效。
      </StatePanel>
    );
  }

  if (done) {
    return (
      <StatePanel
        icon="check"
        title="密码已更新。"
        actions={
          <Link href="/login" className={buttonPrimaryClass}>
            去登录
          </Link>
        }
      >
        所有旧登录已失效，用新密码重新登录。
      </StatePanel>
    );
  }

  return (
    <>
      {error ? (
        <AuthBanner>
          <strong className="font-semibold">{error}</strong>
        </AuthBanner>
      ) : null}

      <form className="mt-6 space-y-4" onSubmit={onSubmit} noValidate>
        <TextField
          id="password"
          name="password"
          type="password"
          label="新密码"
          autoComplete="new-password"
          placeholder="至少 8 位"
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

        <button
          type="submit"
          className={`${buttonPrimaryClass} w-full`}
          disabled={pending}
        >
          {pending ? "正在保存…" : "保存新密码"}
        </button>
      </form>
    </>
  );
}
