"use client";

import Link from "next/link";
import { useEffect, useState, type FormEvent } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import type { Workspace } from "@/lib/api/types";
import { useMe } from "@/lib/auth/use-me";
import { deriveSlug } from "@/lib/slug";
import { AuthBanner } from "@/components/auth/auth-banner";
import {
  buttonGhostClass,
  buttonPrimaryClass,
  inputClass,
  TextField,
} from "@/components/ui/form";

export function NewWorkspaceForm() {
  const me = useMe();
  const [name, setName] = useState("");
  const [slug, setSlug] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [pending, setPending] = useState(false);

  useEffect(() => {
    if (me.error instanceof ApiError && me.error.status === 401) {
      window.location.assign("/login?next=%2Fw%2Fnew");
    }
  }, [me.error]);

  const previewSlug = slug.trim() === "" ? deriveSlug(name) : deriveSlug(slug);

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPending(true);
    setError(null);
    setFieldErrors({});

    try {
      const workspace = await apiFetch<Workspace>("/api/workspaces", {
        method: "POST",
        body: { name, slug: slug.trim() || previewSlug },
      });
      window.location.assign(`/w/${workspace.slug}`);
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
    <form className="space-y-4" onSubmit={onSubmit} noValidate>
      <TextField
        id="name"
        name="name"
        label="工作区名称"
        placeholder="土豆实验室"
        value={name}
        onChange={(event) => setName(event.target.value)}
        error={fieldErrors.name}
        required
      />

      <div>
        <label htmlFor="slug" className="block text-sm font-medium">
          URL 标识 <span className="font-normal text-ink-muted">（可选）</span>
        </label>
        <input
          id="slug"
          name="slug"
          value={slug}
          onChange={(event) => setSlug(event.target.value)}
          aria-invalid={fieldErrors.slug ? true : undefined}
          aria-describedby="slug-hint"
          className={inputClass}
          placeholder="spud-lab"
        />
        <p id="slug-hint" className="mt-1.5 text-xs text-ink-muted">
          留空时会根据名称自动生成。
        </p>
        {fieldErrors.slug ? (
          <p className="mt-1.5 text-sm text-danger">{fieldErrors.slug}</p>
        ) : null}
        <p className="mt-2 rounded-md border border-line bg-paper px-3 py-2 font-mono text-xs text-ink-muted">
          /w/{previewSlug}
          <span className="sr-only">工作区 URL 预览</span>
        </p>
      </div>

      {error ? (
        <AuthBanner>
          <strong className="font-semibold">{error}</strong>
        </AuthBanner>
      ) : null}

      <div className="flex flex-wrap items-center gap-2.5">
        <button
          type="submit"
          className={buttonPrimaryClass}
          disabled={pending || me.isPending}
        >
          {pending ? "正在开辟工作区…" : "创建工作区"}
        </button>
        <Link href="/" className={buttonGhostClass}>
          取消
        </Link>
      </div>
    </form>
  );
}
