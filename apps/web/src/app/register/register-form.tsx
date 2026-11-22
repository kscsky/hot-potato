"use client";

import Link from "next/link";
import { useState, type FormEvent } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { MeResponse } from "@/lib/api/types";
import { usePublicConfig } from "@/lib/api/use-public-config";
import { AuthBanner } from "@/components/auth/auth-banner";
import { StatePanel } from "@/components/ui/state-panel";
import { buttonPrimaryClass, TextField } from "@/components/ui/form";

const linkClass =
  "font-semibold text-ink-muted underline decoration-line underline-offset-4 hover:text-ink";

export function RegisterForm() {
  const config = usePublicConfig();
  const [displayName, setDisplayName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [pending, setPending] = useState(false);
  const [created, setCreated] = useState<MeResponse | null>(null);

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPending(true);
    setError(null);
    setFieldErrors({});

    try {
      const result = await apiFetch<MeResponse>("/api/auth/register", {
        method: "POST",
        body: { email, password, display_name: displayName },
      });
      setCreated(result);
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

  if (config.data?.demo_mode) {
    return (
      <StatePanel
        icon="lock"
        title="演示环境不开放注册。"
        actions={
          <Link href="/login" className={buttonPrimaryClass}>
            去登录
          </Link>
        }
        note="请使用管理员提供的演示账号。"
      >
        演示环境每天重置，不会向真实用户发送邮件。
      </StatePanel>
    );
  }

  if (created) {
    const workspace = created.memberships[0];
    return (
      <StatePanel
        icon="check"
        title="账号已创建。"
        actions={
          <Link
            href={workspace ? `/w/${workspace.workspace_slug}` : "/account"}
            className={buttonPrimaryClass}
          >
            进入工作区
          </Link>
        }
        note="注册即可直接使用，无需验证邮箱。"
      >
        {workspace
          ? `你的工作区「${workspace.workspace_name}」已经准备好了。`
          : "现在可以直接开始使用工作区。"}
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
          id="display_name"
          name="display_name"
          label="显示名称"
          autoComplete="name"
          placeholder="陈默"
          value={displayName}
          onChange={(event) => setDisplayName(event.target.value)}
          error={fieldErrors.display_name}
          required
        />
        <TextField
          id="email"
          name="email"
          type="email"
          label="邮箱"
          autoComplete="email"
          placeholder="you@example.com"
          value={email}
          onChange={(event) => setEmail(event.target.value)}
          error={fieldErrors.email}
          required
        />
        <TextField
          id="password"
          name="password"
          type="password"
          label="密码"
          autoComplete="new-password"
          placeholder="至少 8 位"
          value={password}
          onChange={(event) => setPassword(event.target.value)}
          error={fieldErrors.password}
          hint="至少 8 个字符；注册完成后即可创建或加入工作区。"
          required
        />

        <button
          type="submit"
          className={`${buttonPrimaryClass} w-full`}
          disabled={pending}
        >
          {pending ? "正在创建账号…" : "创建账号"}
        </button>
      </form>

      <div className="mt-4 flex flex-wrap items-center justify-between gap-2 text-[13px] text-ink-muted">
        <p>
          已有账号？{" "}
          <Link className={linkClass} href="/login">
            直接登录
          </Link>
        </p>
        <Link className={linkClass} href="/login/sso">
          组织 SSO
        </Link>
      </div>
    </>
  );
}
