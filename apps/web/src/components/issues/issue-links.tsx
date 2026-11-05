"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import { useIssueLinks } from "@/lib/hooks/platform";
import {
  buttonPrimaryClass,
  buttonSecondaryClass,
  FormError,
  inputClass,
} from "@/components/ui/form";

type IssueLinksProps = {
  slug: string;
  issueId: string;
};

export function IssueLinks({ slug, issueId }: IssueLinksProps) {
  const links = useIssueLinks(slug, issueId);
  const queryClient = useQueryClient();
  const [open, setOpen] = useState(false);
  const [label, setLabel] = useState("");
  const [url, setUrl] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function refresh() {
    await queryClient.invalidateQueries({
      queryKey: ["issue-links", slug, issueId],
    });
  }

  async function add() {
    setBusy(true);
    setError(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/issues/${encodeURIComponent(issueId)}/links`,
        {
          method: "POST",
          body: { provider: "github", label, url },
        },
      );
      setLabel("");
      setUrl("");
      setOpen(false);
      await refresh();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "保存失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  async function remove(linkID: string) {
    setBusy(true);
    setError(null);
    try {
      await apiFetch(
        `/api/workspaces/${encodeURIComponent(slug)}/issues/${encodeURIComponent(issueId)}/links/${encodeURIComponent(linkID)}`,
        { method: "DELETE" },
      );
      await refresh();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "删除失败，请重试。");
    } finally {
      setBusy(false);
    }
  }

  const items = links.data?.links ?? [];

  return (
    <section className="mt-3 rounded-lg border border-line bg-paper-raised p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="font-mono text-[10px] uppercase tracking-wider text-ink-muted">
          GitHub 链接
        </p>
        <button
          type="button"
          className="text-sm font-medium text-ink-muted underline decoration-line underline-offset-4 hover:text-ink"
          onClick={() => {
            setOpen(!open);
            setError(null);
          }}
        >
          添加链接
        </button>
      </div>
      {items.length === 0 ? (
        <p className="mt-2 text-sm text-ink-muted">
          还没有关联的仓库或 PR 链接。首版只读展示，不做双向同步。
        </p>
      ) : (
        <ul className="mt-2 space-y-1 text-sm">
          {items.map((link) => (
            <li key={link.id} className="flex flex-wrap items-center gap-2">
              <a
                href={link.url}
                target="_blank"
                rel="noreferrer"
                className="underline decoration-line underline-offset-4 hover:text-potato"
              >
                {link.label || link.url}
              </a>
              <button
                type="button"
                className="text-xs text-ink-muted hover:text-danger"
                disabled={busy}
                onClick={() => remove(link.id)}
              >
                移除
              </button>
            </li>
          ))}
        </ul>
      )}
      {error ? <FormError>{error}</FormError> : null}
      {open ? (
        <div className="mt-3 space-y-2 rounded-md border border-line bg-paper p-3">
          <div>
            <label
              htmlFor="issue-link-label"
              className="block text-sm font-medium"
            >
              标签
            </label>
            <input
              id="issue-link-label"
              value={label}
              onChange={(event) => setLabel(event.target.value)}
              placeholder="PR #42"
              className={inputClass}
            />
          </div>
          <div>
            <label
              htmlFor="issue-link-url"
              className="block text-sm font-medium"
            >
              URL
            </label>
            <input
              id="issue-link-url"
              value={url}
              onChange={(event) => setUrl(event.target.value)}
              placeholder="https://github.com/org/repo/pull/42"
              className={inputClass}
            />
          </div>
          <div className="flex gap-2">
            <button
              type="button"
              className={buttonPrimaryClass}
              disabled={busy || url.trim() === ""}
              onClick={add}
            >
              保存链接
            </button>
            <button
              type="button"
              className={buttonSecondaryClass}
              onClick={() => setOpen(false)}
            >
              取消
            </button>
          </div>
        </div>
      ) : null}
    </section>
  );
}
