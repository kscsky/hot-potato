"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useEffect, useState } from "react";
import { ApiError } from "@/lib/api/client";
import { useMe } from "@/lib/auth/use-me";
import { useIssue, useRuntimes } from "@/lib/hooks/workspace-data";
import { useIssueArtifacts, useRepositories } from "@/lib/hooks/platform";
import { useComments } from "@/lib/hooks/collaboration";
import {
  findCurrentTurn,
  formatDateTime,
  issueStatusLabel,
  relativeTime,
} from "@/lib/issues";
import { useIssueEvents } from "@/lib/hooks/use-issue-events";
import { ArtifactsPanel } from "@/components/issues/artifacts-panel";
import { CurrentTurnPanel } from "@/components/issues/current-turn-panel";
import { ClarificationPanel } from "@/components/issues/clarification-panel";
import { useClarification } from "@/lib/hooks/clarification";
import { CommentThread } from "@/components/issues/comment-thread";
import { InvocationPanel } from "@/components/issues/invocation-panel";
import { IssueLinks } from "@/components/issues/issue-links";
import { IssueTabs, type IssueTab } from "@/components/issues/issue-tabs";
import { KnowledgePanel } from "@/components/issues/knowledge-panel";
import { PullRequestPanel } from "@/components/issues/pull-request-panel";
import {
  ArtifactsCard,
  MemoryCard,
  RunCard,
} from "@/components/issues/issue-side";
import { RepositoryPanel } from "@/components/issues/repository-panel";
import { RouteRail } from "@/components/issues/route-rail";
import {
  RuntimePicker,
  RuntimeSetupGuide,
  RuntimeWaitingBanner,
} from "@/components/issues/runtime-setup";
import { buttonSecondaryClass } from "@/components/ui/form";

const statusStyles: Record<string, string> = {
  active: "bg-warning-soft text-[#865814]",
  done: "bg-success-soft text-leaf",
  draft: "bg-paper-deep text-ink-muted",
  cancelled: "bg-danger-soft text-danger",
};

export default function IssueDetailPage() {
  const params = useParams<{ workspace: string; id: string }>();
  const slug = params.workspace;
  const issueId = params.id;
  const me = useMe();
  const issue = useIssue(slug, issueId);
  const runtimes = useRuntimes(slug);
  const stream = useIssueEvents(slug, issueId, issue.isSuccess);
  const membership = me.data?.memberships.find(
    (item) => item.workspace_slug === slug,
  );
  const repositories = useRepositories(slug);
  const artifacts = useIssueArtifacts(slug, issueId);
  const comments = useComments(slug, issueId);
  const clarification = useClarification(slug, issueId, issue.isSuccess);
  const [tab, setTab] = useState<IssueTab>("log");
  const [linkCopied, setLinkCopied] = useState(false);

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
      <div className="hp-rise" aria-busy="true">
        <div className="h-4 w-40 animate-pulse rounded bg-paper-deep" />
        <div className="mt-4 h-11 w-2/3 animate-pulse rounded bg-paper-deep" />
        <div className="mt-4 h-4 w-1/2 animate-pulse rounded bg-paper-deep" />
        <div className="issue-layout mt-6">
          <div className="issue-route h-64 animate-pulse rounded-[18px] bg-paper-raised" />
          <div className="issue-main h-96 animate-pulse rounded-[18px] bg-paper-raised" />
          <div className="issue-side h-64 animate-pulse rounded-[18px] bg-paper-raised" />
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
            : "任务可能被归档，或者网络暂时中断。你的运行和交接包都还在。"}
        </p>
        <div className="mt-5 flex items-center justify-center gap-2">
          <Link href={`/w/${slug}/issues`} className={buttonSecondaryClass}>
            全部任务
          </Link>
          {!notFound ? (
            <button
              type="button"
              onClick={() => issue.refetch()}
              className="inline-flex min-h-[42px] items-center justify-center rounded-[10px] bg-ember px-4 py-2.5 text-sm font-semibold text-white hover:bg-ember-strong"
            >
              重新加载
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
  const canManage = membership.role === "owner" || membership.role === "admin";
  const canCancel = canManage || detail.issue.created_by === me.data?.user.id;
  const current = findCurrentTurn(detail.turns, detail.current_turn_id);
  const interventionActive = Boolean(
    current?.state === "waiting" &&
    current.waiting_reason === "agent_failed" &&
    current.holder_kind === "agent" &&
    detail.latest_run?.turn_id === current.id,
  );
  const runtimeList = runtimes.data?.runtimes ?? [];
  const onlineRuntimes = runtimeList.filter((runtime) => runtime.online);
  const canStartRun = canManage || detail.issue.created_by === me.data?.user.id;
  const agentWaiting =
    current?.holder_kind === "agent" && current?.state === "waiting";
  const clarificationSession = clarification.data?.clarification ?? null;
  const clarificationActive = Boolean(
    agentWaiting &&
    clarificationSession &&
    ["checking", "questions", "confirm", "clear", "failed"].includes(
      clarificationSession.status,
    ),
  );
  const showRuntimePicker = Boolean(
    detail.issue.status === "active" &&
    canStartRun &&
    agentWaiting &&
    !interventionActive &&
    !clarificationActive &&
    onlineRuntimes.length > 0,
  );
  const showSetupGuide =
    !interventionActive &&
    detail.issue.status === "active" &&
    !showRuntimePicker &&
    (agentWaiting ? onlineRuntimes.length === 0 : runtimeList.length === 0);
  const defaultOnlineRuntime =
    onlineRuntimes.find((runtime) => runtime.is_default) ?? onlineRuntimes[0];
  const runRuntimeHint =
    agentWaiting && !detail.latest_run
      ? {
          label: onlineRuntimes.length === 0 ? "等待运行时" : "等待开始",
          runtimeName:
            onlineRuntimes.length === 0
              ? "未绑定"
              : `${defaultOnlineRuntime?.name ?? "默认运行时"}${
                  defaultOnlineRuntime?.is_default ? " · 默认" : ""
                }`,
          sandbox:
            onlineRuntimes.length === 0
              ? "尚未分配"
              : defaultOnlineRuntime?.sandbox_kind === "container"
                ? `容器 · ${defaultOnlineRuntime?.sandbox_ref || "container"}`
                : "宿主直接执行",
          note:
            onlineRuntimes.length === 0
              ? "完成运行时引导并指派智能体后，会自动创建 run。"
              : "开始执行后自动创建 run，日志实时出现在下方。",
        }
      : null;
  const repo = detail.issue.repository_id
    ? repositories.data?.repositories.find(
        (item) => item.id === detail.issue.repository_id,
      )
    : undefined;
  const diffCount =
    artifacts.data?.artifacts.filter((artifact) => artifact.kind === "diff")
      .length ?? 0;
  const commentCount = comments.data?.comments.length ?? 0;
  const branch = detail.issue.repository_branch;
  const baseline = detail.issue.repository_baseline;
  const head = detail.latest_run?.repository_head;

  async function copyLink() {
    try {
      await navigator.clipboard.writeText(window.location.href);
      setLinkCopied(true);
      window.setTimeout(() => setLinkCopied(false), 1800);
    } catch {
      setLinkCopied(false);
    }
  }

  function viewTab(next: IssueTab) {
    setTab(next);
    document
      .getElementById("issue-tabs")
      ?.scrollIntoView({ behavior: "smooth", block: "start" });
  }

  return (
    <div className="hp-rise">
      <header className="pb-6">
        <div className="flex flex-wrap items-center gap-2 text-[13px] text-ink-muted">
          <Link href={`/w/${slug}/issues`} className="hover:text-ember-strong">
            任务
          </Link>
          <span className="text-[#a0afb4]">/</span>
          <span>
            {detail.issue.playbook_name || `#${detail.issue.id.slice(0, 8)}`}
          </span>
        </div>

        <div className="mt-3 flex flex-wrap items-start justify-between gap-5">
          <div className="min-w-0">
            <h1 className="max-w-[1000px] overflow-hidden font-display text-[clamp(32px,3.2vw,44px)] font-medium leading-[1.14] tracking-[-0.04em] break-words">
              <span className="hp-title-reveal">{detail.issue.title}</span>
            </h1>
            <div className="mt-3.5 flex flex-wrap items-center gap-x-3.5 gap-y-2 text-[13px] text-ink-muted">
              <span
                className={`inline-flex items-center rounded-full px-2.5 py-1 text-[13px] font-medium ${
                  statusStyles[detail.issue.status] ?? statusStyles.draft
                }`}
              >
                {issueStatusLabel(detail.issue.status)}
              </span>
              <span>创建于 {formatDateTime(detail.issue.created_at)}</span>
              <span className="text-[#a0afb4]">/</span>
              <span>
                {detail.turns.length} 棒 · 完成 {doneCount} 棒
              </span>
              <span className="text-[#a0afb4]">/</span>
              <span>更新 {relativeTime(detail.issue.updated_at)}</span>
              <span
                className="inline-flex items-center gap-1.5"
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
          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              onClick={copyLink}
              className={buttonSecondaryClass}
            >
              {linkCopied ? "已复制链接" : "复制链接"}
            </button>
            <Link
              href={`/w/${slug}/issues`}
              className="inline-flex min-h-[42px] items-center justify-center rounded-[10px] px-4 py-2.5 text-sm font-semibold text-ink-muted hover:bg-paper-deep hover:text-ink"
            >
              全部任务
            </Link>
          </div>
        </div>

        {detail.issue.description ? (
          <p className="mt-3.5 max-w-[850px] text-base leading-[1.65] text-ink-muted">
            {detail.issue.description}
          </p>
        ) : null}

        {detail.issue.playbook_id ? (
          <p className="mt-3 text-[13px] text-ink-muted">
            来自路线模板{" "}
            {detail.issue.playbook_name || detail.issue.playbook_id}
            {detail.issue.playbook_version
              ? ` v${detail.issue.playbook_version}`
              : ""}
            {detail.issue.squad_name ? ` · ${detail.issue.squad_name}` : ""}
          </p>
        ) : null}

        {detail.issue.repository_id ? (
          <div
            aria-label="仓库上下文"
            className="mt-5 flex flex-wrap items-center gap-x-[18px] gap-y-2 rounded-[12px] bg-slate px-4 py-3 text-[13px] text-[#b9c9ce]"
          >
            <span>
              <strong className="font-semibold text-[#f1f7f7]">
                {repo?.name ?? detail.issue.repository_id}
              </strong>{" "}
              · {repo?.execution_mode ?? "worktree"}
            </span>
            <span>
              分支{" "}
              <span className="rounded-[5px] bg-[#2a424b] px-1.5 py-0.5 text-[#d9e8e8]">
                {branch || "等待分支"}
              </span>
            </span>
            <span>
              baseline{" "}
              <span className="text-[#d9e8e8]">
                {baseline ? baseline.slice(0, 12) : "—"}
              </span>
            </span>
            <span>
              head{" "}
              <span className="text-[#d9e8e8]">
                {head ? head.slice(0, 12) : "—"}
              </span>
            </span>
            {diffCount > 0 ? <span>{diffCount} 个 Diff 产物</span> : null}
            <span className="ml-auto inline-flex items-center gap-1.5 rounded-full bg-[#2a424b] px-2.5 py-1 text-[12px] text-[#d9e8e8]">
              <span
                className={`h-[6px] w-[6px] rounded-full ${
                  current?.state === "waiting" ? "bg-butter" : "bg-[#55ad88]"
                }`}
              />
              {current?.state === "waiting"
                ? "等待处理"
                : (repo?.execution_mode ?? "worktree")}
            </span>
          </div>
        ) : null}
      </header>

      <div className="issue-layout">
        <div className="issue-route">
          <RouteRail
            turns={detail.turns}
            currentTurnId={detail.current_turn_id}
          />
        </div>

        <div className="issue-main">
          {clarificationActive ? null : (
            <CurrentTurnPanel
              slug={slug}
              detail={detail}
              role={membership.role}
              userId={me.data?.user.id ?? ""}
              onRefresh={() => void issue.refetch()}
              onViewDiff={() => viewTab("diff")}
              runtimePickAvailable={showRuntimePicker}
            />
          )}

          {clarificationActive && clarificationSession ? (
            <ClarificationPanel
              key={`${clarificationSession.invocation_id}-${clarificationSession.round}-${clarificationSession.status}`}
              slug={slug}
              issueId={detail.issue.id}
              session={clarificationSession}
              onStarted={() => {
                setTab("log");
                void issue.refetch();
                void clarification.refetch();
              }}
              onRefresh={() => {
                void issue.refetch();
                void clarification.refetch();
              }}
            />
          ) : null}

          {showRuntimePicker && current ? (
            <RuntimePicker
              key={current.id}
              slug={slug}
              detail={detail}
              turnId={current.id}
              runtimes={runtimeList}
              canSetDefault={canManage}
              onStarted={() => {
                setTab("log");
                void issue.refetch();
              }}
            />
          ) : null}

          {showSetupGuide ? (
            <>
              {!agentWaiting ? (
                <RuntimeWaitingBanner
                  slug={slug}
                  hasRuntimes={runtimeList.length > 0}
                />
              ) : null}
              <RuntimeSetupGuide
                slug={slug}
                hasRuntimes={runtimeList.length > 0}
              />
            </>
          ) : null}

          <PullRequestPanel
            slug={slug}
            detail={detail}
            onRefresh={() => void issue.refetch()}
          />

          <InvocationPanel
            slug={slug}
            issueId={detail.issue.id}
            canPromote={
              canManage ||
              detail.issue.created_by === me.data?.user.id ||
              (current?.holder_kind === "member" &&
                current.holder_id === me.data?.user.id)
            }
            promotableTurn={
              current?.state === "ready" && current.holder_kind === "member"
            }
            hasPlaybook={Boolean(detail.issue.playbook_id)}
            onRefresh={() => void issue.refetch()}
          />

          {!interventionActive ? (
            <section
              aria-labelledby="comments-title"
              className="mt-4 overflow-hidden rounded-[18px] bg-paper-raised"
            >
              <div className="flex items-center justify-between gap-3 px-6 pb-2.5 pt-5">
                <h2 id="comments-title" className="text-base font-semibold">
                  讨论
                </h2>
                <span className="text-[13px] text-ink-muted">
                  {commentCount} 条评论
                </span>
              </div>
              <div className="px-6 pb-6">
                <CommentThread
                  slug={slug}
                  issueId={detail.issue.id}
                  userId={me.data?.user.id ?? ""}
                  role={membership.role}
                  active
                />
              </div>
            </section>
          ) : null}

          {!interventionActive ? (
            <IssueTabs
              slug={slug}
              detail={detail}
              tab={tab}
              onTabChange={setTab}
              canCancel={canCancel}
            />
          ) : null}
        </div>

        <aside className="issue-side">
          <RunCard
            detail={detail}
            runtimeHint={runRuntimeHint}
            onViewLog={() => {
              if (interventionActive) {
                document
                  .querySelector(".ip-live-log")
                  ?.scrollIntoView({ behavior: "smooth", block: "center" });
              } else {
                viewTab("log");
              }
            }}
          />
          {!interventionActive ? (
            <>
              <RepositoryPanel
                slug={slug}
                detail={detail}
                canManage={canManage}
                onRefresh={() => void issue.refetch()}
              />
              <ArtifactsCard
                slug={slug}
                detail={detail}
                onViewArtifacts={() =>
                  document
                    .getElementById("issue-artifacts")
                    ?.scrollIntoView({ behavior: "smooth", block: "start" })
                }
              />
              <MemoryCard slug={slug} detail={detail} />
            </>
          ) : null}
        </aside>
      </div>

      <KnowledgePanel
        slug={slug}
        detail={detail}
        canManage={canManage}
        onRefresh={() => void issue.refetch()}
      />
      <IssueLinks slug={slug} issueId={detail.issue.id} />
      <ArtifactsPanel slug={slug} issueId={detail.issue.id} />
    </div>
  );
}
