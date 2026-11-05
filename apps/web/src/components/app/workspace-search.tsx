"use client";

import { useRouter } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import type { IssueSummary, KnowledgeEntry, Member } from "@/lib/api/types";

type WorkspaceSearchProps = {
  slug: string;
  issues: IssueSummary[];
  members: Member[];
  knowledge: KnowledgeEntry[];
};

export function WorkspaceSearch({
  slug,
  issues,
  members,
  knowledge,
}: WorkspaceSearchProps) {
  const router = useRouter();
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const inputRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    function onKeyDown(event: KeyboardEvent) {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
        event.preventDefault();
        setOpen(true);
      }
    }
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, []);

  useEffect(() => {
    if (open) {
      window.setTimeout(() => inputRef.current?.focus(), 0);
    }
  }, [open]);

  function close() {
    setOpen(false);
    setQuery("");
  }

  const needle = query.trim().toLowerCase();
  const issueResults = needle
    ? issues
        .filter((issue) => issue.title.toLowerCase().includes(needle))
        .slice(0, 6)
    : [];
  const memberResults = needle
    ? members
        .filter(
          (member) =>
            member.display_name.toLowerCase().includes(needle) ||
            member.email.toLowerCase().includes(needle),
        )
        .slice(0, 4)
    : [];
  const knowledgeResults = needle
    ? knowledge
        .filter(
          (entry) =>
            entry.title.toLowerCase().includes(needle) ||
            entry.body.toLowerCase().includes(needle),
        )
        .slice(0, 4)
    : [];
  const hasResults =
    issueResults.length + memberResults.length + knowledgeResults.length > 0;

  function go(href: string) {
    close();
    router.push(href);
  }

  return (
    <>
      <button
        type="button"
        onClick={() => setOpen(true)}
        aria-label="搜索任务、成员和记忆"
        className="inline-flex min-h-10 items-center gap-2.5 rounded-[10px] bg-paper-deep px-3 text-[13px] text-ink-muted transition-colors hover:bg-line hover:text-ink sm:min-w-[242px]"
      >
        <svg
          aria-hidden="true"
          viewBox="0 0 24 24"
          className="h-4 w-4"
          fill="none"
          stroke="currentColor"
          strokeWidth="1.8"
          strokeLinecap="round"
        >
          <circle cx="11" cy="11" r="7" />
          <path d="m20 20-3.5-3.5" />
        </svg>
        <span className="hidden sm:inline">搜索任务、成员和记忆</span>
        <span className="ml-auto hidden rounded-[5px] bg-paper-raised px-1.5 py-0.5 text-[11px] text-ink sm:inline">
          ⌘K
        </span>
      </button>

      {open ? (
        <div
          className="fixed inset-0 z-[80] flex items-start justify-center bg-slate/50 px-4 pt-[12vh]"
          onClick={close}
        >
          <div
            role="dialog"
            aria-modal="true"
            aria-label="搜索"
            className="w-full max-w-[620px] overflow-hidden rounded-[16px] bg-paper-raised shadow-[0_24px_64px_rgba(15,33,40,0.24)]"
            onClick={(event) => event.stopPropagation()}
          >
            <div className="flex items-center gap-3 px-5 py-4">
              <svg
                aria-hidden="true"
                viewBox="0 0 24 24"
                className="h-5 w-5 shrink-0 text-ink-muted"
                fill="none"
                stroke="currentColor"
                strokeWidth="1.8"
                strokeLinecap="round"
              >
                <circle cx="11" cy="11" r="7" />
                <path d="m20 20-3.5-3.5" />
              </svg>
              <input
                ref={inputRef}
                value={query}
                onChange={(event) => setQuery(event.target.value)}
                onKeyDown={(event) => {
                  if (event.key === "Escape") close();
                }}
                placeholder="搜索任务标题、成员或团队记忆…"
                aria-label="搜索关键词"
                className="w-full border-0 bg-transparent text-base text-ink outline-none placeholder:text-ink-muted/70"
              />
              <button
                type="button"
                onClick={close}
                className="rounded-[6px] bg-paper-deep px-2 py-1 text-[11px] text-ink-muted"
              >
                ESC
              </button>
            </div>

            <div className="max-h-[52vh] overflow-y-auto border-t border-line px-2 py-2">
              {!needle ? (
                <p className="px-3 py-6 text-sm text-ink-muted">
                  输入关键词，搜索任务、成员和团队记忆。
                </p>
              ) : !hasResults ? (
                <p className="px-3 py-6 text-sm text-ink-muted">
                  没有找到匹配的内容。
                </p>
              ) : (
                <>
                  <SearchGroup label="任务">
                    {issueResults.map((issue) => (
                      <SearchRow
                        key={issue.id}
                        title={issue.title}
                        meta={`${issue.turn_count} 棒 · 已完成 ${issue.done_count}`}
                        onClick={() => go(`/w/${slug}/issues/${issue.id}`)}
                      />
                    ))}
                  </SearchGroup>
                  <SearchGroup label="成员">
                    {memberResults.map((member) => (
                      <SearchRow
                        key={member.user_id}
                        title={member.display_name}
                        meta={member.email}
                        onClick={() => go(`/w/${slug}/members`)}
                      />
                    ))}
                  </SearchGroup>
                  <SearchGroup label="团队记忆">
                    {knowledgeResults.map((entry) => (
                      <SearchRow
                        key={entry.id}
                        title={entry.title}
                        meta={entry.body.slice(0, 60)}
                        onClick={() => go(`/w/${slug}/knowledge`)}
                      />
                    ))}
                  </SearchGroup>
                </>
              )}
            </div>
          </div>
        </div>
      ) : null}
    </>
  );
}

function SearchGroup({
  label,
  children,
}: {
  label: string;
  children: React.ReactNode;
}) {
  const items = Array.isArray(children) ? children : [children];
  if (items.every((item) => item === null || item === undefined)) return null;
  return (
    <div className="py-1">
      <p className="px-3 py-1.5 text-[11px] font-medium text-ink-muted">
        {label}
      </p>
      {children}
    </div>
  );
}

function SearchRow({
  title,
  meta,
  onClick,
}: {
  title: string;
  meta: string;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      className="flex w-full items-baseline justify-between gap-4 rounded-[10px] px-3 py-2.5 text-left transition-colors hover:bg-paper-deep"
    >
      <span className="min-w-0 truncate text-sm font-medium">{title}</span>
      <span className="max-w-[45%] shrink-0 truncate text-[12px] text-ink-muted">
        {meta}
      </span>
    </button>
  );
}
