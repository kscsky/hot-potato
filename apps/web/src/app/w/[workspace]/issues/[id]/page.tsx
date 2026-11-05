"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useEffect } from "react";
import { ApiError } from "@/lib/api/client";
import { useMe } from "@/lib/auth/use-me";
import { useIssue } from "@/lib/hooks/workspace-data";
import { issueStatusLabel } from "@/lib/issues";
import { useIssueEvents } from "@/lib/hooks/use-issue-events";
import { ArtifactsPanel } from "@/components/issues/artifacts-panel";
import { CurrentTurnPanel } from "@/components/issues/current-turn-panel";
import { ContextTabs } from "@/components/issues/context-tabs";
import { IssueLinks } from "@/components/issues/issue-links";
import { KnowledgePanel } from "@/components/issues/knowledge-panel";
import { RepositoryPanel } from "@/components/issues/repository-panel";
import { RouteRail } from "@/components/issues/route-rail";

const statusStyles: Record<string, string> = {
  active: "bg-butter text-ink",
  done: "bg-leaf text-paper-raised",
  draft: "border border-line bg-paper text-ink-muted",
  cancelled: "border border-danger bg-paper text-danger",
};

export default function IssueDetailPage() {
  const params = useParams<{ workspace: string; id: string }>();
  const slug = params.workspace;
  const issueId = params.id;
  const me = useMe();
  const issue = useIssue(slug, issueId);
  const stream = useIssueEvents(slug, issueId, issue.isSuccess);
  const membership = me.data?.memberships.find(
    (item) => item.workspace_slug === slug,
  );

  useEffect(() => {
    function onKeyDown(event: KeyboardEvent) {
      if (event.key !== "p" || event.metaKey || event.ctrlKey || event.altKey) {
        return;
      }
      const target = event.target as HTMLElement | null;
      if (target && ["INPUT", "TEXTAREA", "SELECT"].includes(target.tagName)) {
        return;
      }
      const field = document.getElementById("pass-summary");
      if (field instanceof HTMLTextAreaElement) {
        event.preventDefault();
        field.focus();
      }
    }
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, []);

  if (issue.isPending || me.isPending) {
    return (
      <div className="animate-pulse space-y-4" aria-busy="true">
        <div className="h-4 w-40 rounded bg-line/60" />
        <div className="h-9 w-2/3 rounded bg-line/60" />
        <div className="grid gap-4 xl:grid-cols-[280px_1fr_320px]">
          <div className="h-64 rounded-lg bg-line/40" />
          <div className="h-96 rounded-lg bg-line/40" />
          <div className="h-64 rounded-lg bg-line/40" />
        </div>
      </div>
    );
  }

  if (issue.isError) {
    const notFound =
      issue.error instanceof ApiError && issue.error.status === 404;
    return (
      <div className="mx-auto max-w-md py-16 text-center">
        <h1 className="font-display text-2xl font-semibold">
          {notFound ? "这个任务不归你。" : "任务加载失败。"}
        </h1>
        <p className="mt-2 text-ink-muted">
          {notFound
            ? "它可能属于别的工作区，或者从未存在。"
            : "请检查 API 后重试。"}
        </p>
        <div className="mt-5 flex items-center justify-center gap-2">
          <Link
            href={`/w/${slug}/issues`}
            className="rounded-md border border-line bg-paper-raised px-4 py-2 font-medium hover:border-potato"
          >
            全部任务
          </Link>
          {!notFound ? (
            <button
              type="button"
              onClick={() => issue.refetch()}
              className="rounded-md bg-ember px-4 py-2 font-medium text-paper-raised hover:bg-ember-strong"
            >
              重试
            </button>
          ) : null}
        </div>
      </div>
    );
  }

  const detail = issue.data;
  if (!detail || !membership) {
    return null;
  }

  const doneCount = detail.turns.filter((turn) => turn.state === "done").length;
  const streamLabel =
    stream === "live"
      ? "实时"
      : stream === "reconnecting"
        ? "重连中"
        : "连接中";

  return (
    <div>
      <nav aria-label="面包屑" className="text-sm text-ink-muted">
        <Link
          href={`/w/${slug}/issues`}
          className="underline decoration-line underline-offset-4 hover:text-ink"
        >
          ← 全部任务
        </Link>
      </nav>

      <header className="mt-4">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="min-w-0">
            <h1 className="font-display text-3xl font-semibold tracking-tight">
              {detail.issue.title}
            </h1>
            <div className="mt-2 flex flex-wrap items-center gap-3 text-sm text-ink-muted">
              <span
                className={`rounded-full px-2.5 py-1 font-mono text-[10px] uppercase tracking-[0.12em] ${
                  statusStyles[detail.issue.status] ?? statusStyles.draft
                }`}
              >
                {issueStatusLabel(detail.issue.status)}
              </span>
              <span>
                已完成 {doneCount} / {detail.turns.length} 棒
              </span>
              <span
                className="inline-flex items-center gap-1.5 font-mono text-[10px] uppercase tracking-wider"
                title={`实时更新：${streamLabel}`}
              >
                <span
                  aria-hidden="true"
                  className={`h-1.5 w-1.5 rounded-full ${
                    stream === "live"
                      ? "bg-leaf"
                      : stream === "reconnecting"
                        ? "bg-ember"
                        : "bg-line"
                  }`}
                />
                {streamLabel}
              </span>
            </div>
          </div>
        </div>
        {detail.issue.playbook_id ? (
          <p className="mt-2 font-mono text-[10px] uppercase tracking-wider text-ink-muted">
            来自路线模板{" "}
            {detail.issue.playbook_name || detail.issue.playbook_id}
            {detail.issue.playbook_version
              ? ` v${detail.issue.playbook_version}`
              : ""}
            {detail.issue.squad_name ? ` · ${detail.issue.squad_name}` : ""}
          </p>
        ) : null}
        {detail.issue.description ? (
          <p className="mt-3 max-w-3xl leading-relaxed text-ink-muted">
            {detail.issue.description}
          </p>
        ) : null}
      </header>

      <RepositoryPanel
        slug={slug}
        detail={detail}
        canManage={membership.role === "owner" || membership.role === "admin"}
        onRefresh={() => void issue.refetch()}
      />
      <KnowledgePanel
        slug={slug}
        detail={detail}
        canManage={membership.role === "owner" || membership.role === "admin"}
        onRefresh={() => void issue.refetch()}
      />
      <IssueLinks slug={slug} issueId={detail.issue.id} />

      <div className="mt-6 grid gap-6 xl:grid-cols-[280px_minmax(0,1fr)_320px]">
        <RouteRail
          turns={detail.turns}
          currentTurnId={detail.current_turn_id}
        />
        <CurrentTurnPanel
          slug={slug}
          detail={detail}
          role={membership.role}
          userId={me.data?.user.id ?? ""}
          onRefresh={() => void issue.refetch()}
        />
        <ContextTabs
          detail={detail}
          slug={slug}
          userId={me.data?.user.id ?? ""}
          role={membership.role}
        />
      </div>

      <ArtifactsPanel slug={slug} issueId={detail.issue.id} />
    </div>
  );
}
