"use client";

import Link from "next/link";
import { useParams, usePathname } from "next/navigation";
import { useEffect, useState } from "react";
import { ApiError, apiFetch } from "@/lib/api/client";
import { usePublicConfig } from "@/lib/api/use-public-config";
import { useMe } from "@/lib/auth/use-me";
import { RelayMark } from "@/components/brand/relay-mark";
import { EmailVerificationBanner } from "@/components/app/email-verification-banner";
import { NotificationBell } from "@/components/app/notification-bell";
import { WorkspaceSearch } from "@/components/app/workspace-search";
import { useInbox, useUserEvents } from "@/lib/hooks/collaboration";
import {
  useAgents,
  useDashboardIssues,
  useMembers,
  useRuntimes,
} from "@/lib/hooks/workspace-data";
import {
  useAutopilots,
  useIntegrations,
  useKnowledge,
  usePlaybooks,
  useRepositories,
  useRepositoryStatuses,
  useSkills,
  useSquads,
} from "@/lib/hooks/platform";
import {
  useChannels,
  useChats,
  useProjects,
  useTriggers,
} from "@/lib/hooks/platform-v2";
import { roleLabel } from "@/lib/issues";

type NavItem = {
  href: string;
  label: string;
  exact?: boolean;
};

type NavGroup = {
  title: string;
  items: NavItem[];
};

function navGroups(slug: string, saas: boolean): NavGroup[] {
  const accountItems: NavItem[] = [
    { href: `/w/${slug}/settings/vcs`, label: "GitHub" },
    { href: "/account/tokens", label: "PAT" },
    { href: "/cli/docs", label: "CLI" },
  ];
  if (saas) accountItems.push({ href: "/orgs", label: "组织" });
  return [
    {
      title: "工作台",
      items: [
        { href: `/w/${slug}/issues`, label: "任务" },
        { href: `/w/${slug}`, label: "总览", exact: true },
        { href: `/w/${slug}/inbox`, label: "我的回合" },
        { href: `/w/${slug}/chats`, label: "Chat" },
      ],
    },
    {
      title: "团队",
      items: [
        { href: `/w/${slug}/squads`, label: "小队" },
        { href: `/w/${slug}/playbooks`, label: "路线模板" },
        { href: `/w/${slug}/agents`, label: "智能体" },
        { href: `/w/${slug}/members`, label: "成员" },
      ],
    },
    {
      title: "项目",
      items: [{ href: `/w/${slug}/projects`, label: "项目" }],
    },
    {
      title: "接入",
      items: [
        { href: `/w/${slug}/triggers`, label: "触发端点" },
        { href: `/w/${slug}/channels`, label: "渠道" },
        { href: `/w/${slug}/integrations`, label: "出站通知" },
      ],
    },
    {
      title: "能力",
      items: [
        { href: `/w/${slug}/knowledge`, label: "团队记忆" },
        { href: `/w/${slug}/skills`, label: "技能" },
        { href: `/w/${slug}/mcp`, label: "MCP 服务器" },
        { href: `/w/${slug}/autopilots`, label: "自动派发" },
        { href: `/w/${slug}/adapters`, label: "适配器" },
      ],
    },
    {
      title: "资源",
      items: [
        { href: `/w/${slug}/repositories`, label: "仓库" },
        { href: `/w/${slug}/runtimes`, label: "运行时" },
        { href: `/w/${slug}/settings/storage`, label: "存储" },
      ],
    },
    {
      title: "账户",
      items: accountItems,
    },
    {
      title: "设置",
      items: [
        { href: `/w/${slug}/settings`, label: "工作区设置" },
        { href: `/w/${slug}/usage`, label: "用量" },
      ],
    },
  ];
}

function isActive(pathname: string, item: NavItem) {
  return item.exact ? pathname === item.href : pathname.startsWith(item.href);
}

function ProductFrame({ children }: { children: React.ReactNode }) {
  return (
    <div className="product-theme min-h-dvh bg-paper text-ink">{children}</div>
  );
}

export function AppShell({ children }: { children: React.ReactNode }) {
  const me = useMe();
  const publicConfig = usePublicConfig();
  const params = useParams<{ workspace: string }>();
  const pathname = usePathname();
  const slug = params.workspace;
  const [signingOut, setSigningOut] = useState(false);
  const [drawerOpen, setDrawerOpen] = useState(false);

  useUserEvents(slug);
  const inbox = useInbox(slug);
  const issues = useDashboardIssues(slug);
  const members = useMembers(slug);
  const squads = useSquads(slug);
  const playbooks = usePlaybooks(slug);
  const agents = useAgents(slug);
  const knowledge = useKnowledge(slug, "");
  const skills = useSkills(slug);
  const autopilots = useAutopilots(slug);
  const integrations = useIntegrations(slug);
  const repositories = useRepositories(slug);
  const runtimes = useRuntimes(slug);
  const channels = useChannels(slug);
  const chats = useChats(slug);
  const projects = useProjects(slug);
  const triggers = useTriggers(slug);
  const repositoryStatuses = useRepositoryStatuses(
    slug,
    (repositories.data?.repositories ?? []).map((repository) => repository.id),
  );

  const inboxCount = Object.values(inbox.data?.counts ?? {}).reduce(
    (sum, count) => sum + count,
    0,
  );

  useEffect(() => {
    if (me.error instanceof ApiError && me.error.status === 401) {
      window.location.assign(`/login?next=${encodeURIComponent(pathname)}`);
    }
  }, [me.error, pathname]);

  useEffect(() => {
    function onKeyDown(event: KeyboardEvent) {
      if (event.key === "Escape") setDrawerOpen(false);
    }
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, []);

  useEffect(() => {
    document.body.style.overflow = drawerOpen ? "hidden" : "";
    return () => {
      document.body.style.overflow = "";
    };
  }, [drawerOpen]);

  if (me.isPending) {
    return (
      <ProductFrame>
        <div className="flex min-h-dvh items-center justify-center">
          <div className="flex items-center gap-3 text-ink-muted">
            <RelayMark className="h-8 w-8 hp-pulse" />
            <span className="text-[13px] font-medium tracking-[0.08em]">
              正在接取…
            </span>
          </div>
        </div>
      </ProductFrame>
    );
  }

  if (
    me.isError &&
    !(me.error instanceof ApiError && me.error.status === 401)
  ) {
    return (
      <ProductFrame>
        <div className="mx-auto flex min-h-dvh max-w-md flex-col items-center justify-center gap-4 px-6 text-center">
          <h1 className="font-display text-2xl font-semibold">
            这个工作区暂时打不开。
          </h1>
          <p className="text-ink-muted">
            无法加载登录状态，请检查 API 后重试。
          </p>
          <button
            type="button"
            className="rounded-[10px] bg-ember px-4 py-2.5 text-sm font-semibold text-white hover:bg-ember-strong"
            onClick={() => me.refetch()}
          >
            重试
          </button>
        </div>
      </ProductFrame>
    );
  }

  if (!me.data) {
    return null;
  }

  const membership = me.data.memberships.find(
    (item) => item.workspace_slug === slug,
  );

  if (!membership) {
    return (
      <ProductFrame>
        <div className="mx-auto flex min-h-dvh max-w-md flex-col items-center justify-center gap-4 px-6 text-center">
          <h1 className="font-display text-2xl font-semibold">
            这块地不归你。
          </h1>
          <p className="text-ink-muted">工作区不存在，或者你还不是它的成员。</p>
          <Link
            href="/account"
            className="rounded-[10px] bg-ember px-4 py-2.5 text-sm font-semibold text-white hover:bg-ember-strong"
          >
            前往账号设置
          </Link>
        </div>
      </ProductFrame>
    );
  }

  const groups = navGroups(slug, Boolean(publicConfig.data?.features?.saas));
  const flatItems = groups.flatMap((group) => group.items);
  const activeItem =
    flatItems.find((item) => isActive(pathname, item)) ?? flatItems[0];
  const isIssueDetail = /\/issues\/[^/]+$/.test(pathname);

  const counts: Record<string, number | undefined> = {
    inbox: inboxCount,
    issues: issues.data?.issues.length,
    chats: chats.data?.sessions.length,
    squads: squads.data?.squads.length,
    playbooks: playbooks.data?.playbooks.length,
    agents: agents.data?.agents.length,
    members: members.data?.members.length,
    projects: projects.data?.projects.length,
    knowledge: knowledge.data?.entries.length,
    skills: skills.data?.skills.length,
    autopilots: autopilots.data?.autopilots.length,
    integrations: integrations.data?.endpoints.length,
    triggers: triggers.data?.endpoints.length,
    channels: channels.data?.channels.length,
    repositories: repositories.data?.repositories.length,
    runtimes: runtimes.data?.runtimes.length,
  };

  const runtimeList = runtimes.data?.runtimes ?? [];
  const offlineRuntimes = runtimeList.filter(
    (runtime) => !runtime.online,
  ).length;

  const pendingChannels = (channels.data?.channels ?? []).filter(
    (channel) =>
      channel.status === "invalid" ||
      (channel.enabled &&
        (!channel.default_issue_id || !channel.default_agent_id)),
  ).length;
  const busyRepositories = repositoryStatuses.filter((query) =>
    Boolean(query.data?.busy_issue_id),
  ).length;

  function countFor(item: NavItem) {
    if (item.href.endsWith("/inbox")) return counts.inbox;
    if (item.href.endsWith("/issues")) return counts.issues;
    if (item.href.endsWith("/chats")) return counts.chats;
    if (item.href.endsWith("/squads")) return counts.squads;
    if (item.href.endsWith("/playbooks")) return counts.playbooks;
    if (item.href.endsWith("/agents")) return counts.agents;
    if (item.href.endsWith("/members")) return counts.members;
    if (item.href.endsWith("/projects")) return counts.projects;
    if (item.href.endsWith("/knowledge")) return counts.knowledge;
    if (item.href.endsWith("/skills")) return counts.skills;
    if (item.href.endsWith("/autopilots")) return counts.autopilots;
    if (item.href.endsWith("/integrations")) return counts.integrations;
    if (item.href.endsWith("/triggers")) return counts.triggers;
    if (item.href.endsWith("/channels")) {
      return pendingChannels > 0 ? undefined : counts.channels;
    }
    if (item.href.endsWith("/repositories")) {
      return busyRepositories > 0 ? undefined : counts.repositories;
    }
    if (item.href.endsWith("/runtimes")) {
      return offlineRuntimes > 0 ? undefined : counts.runtimes;
    }
    return undefined;
  }

  function statusFor(item: NavItem) {
    if (item.href.endsWith("/channels") && pendingChannels > 0) {
      return {
        label: `${pendingChannels} 待配置`,
        dot: "bg-butter",
      };
    }
    if (item.href.endsWith("/repositories") && busyRepositories > 0) {
      return {
        label: `${busyRepositories} 占用`,
        dot: "bg-butter",
      };
    }
    if (item.href.endsWith("/runtimes") && offlineRuntimes > 0) {
      return {
        label: `${offlineRuntimes} 离线`,
        dot: "bg-[#e47a71]",
      };
    }
    return null;
  }

  async function signOut() {
    setSigningOut(true);
    try {
      await apiFetch("/api/auth/logout", { method: "POST" });
    } catch {
      // Cookies are cleared server-side when possible; still leave the app.
    }
    window.location.assign("/login");
  }

  return (
    <ProductFrame>
      <a
        href="#workspace-main"
        className="sr-only focus:not-sr-only focus:fixed focus:left-4 focus:top-4 focus:z-[90] focus:rounded-[10px] focus:bg-slate focus:px-4 focus:py-2 focus:text-white"
      >
        跳到正文
      </a>

      <div className="min-h-dvh lg:grid lg:grid-cols-[248px_minmax(0,1fr)]">
        {drawerOpen ? (
          <button
            type="button"
            aria-label="关闭导航"
            className="fixed inset-0 z-30 bg-slate/50 lg:hidden"
            onClick={() => setDrawerOpen(false)}
          />
        ) : null}

        <aside
          aria-label="工作区导航"
          className={`fixed inset-y-0 left-0 z-40 flex h-dvh w-[min(86vw,290px)] flex-col bg-slate text-[#eef5f5] shadow-[0_24px_64px_rgba(15,33,40,0.24)] transition-transform duration-200 lg:sticky lg:top-0 lg:z-auto lg:w-auto lg:translate-x-0 lg:shadow-none ${
            drawerOpen ? "translate-x-0" : "-translate-x-full"
          }`}
        >
          <div className="flex min-h-[76px] items-center justify-between gap-2 px-5 py-[18px]">
            <Link
              href={`/w/${slug}`}
              onClick={() => setDrawerOpen(false)}
              aria-label="Hot Potato 工作区首页"
              className="inline-flex min-w-0 items-center gap-[11px]"
            >
              <RelayMark className="h-9 w-9 shrink-0" />
              <span className="font-display text-xl font-semibold tracking-[-0.035em] text-white">
                Hot Potato
              </span>
            </Link>
            <span className="hidden lg:block">
              <NotificationBell slug={slug} tone="dark" />
            </span>
          </div>

          <div className="mx-3 mb-3.5 rounded-[12px] bg-slate-raised px-4 py-[15px]">
            <p className="text-[15px] font-semibold leading-[1.35]">
              {membership.workspace_name}
            </p>
            <p className="mt-0.5 break-words text-[13px] text-slate-muted">
              /w/{slug} ·{" "}
              {members.data?.members.length
                ? `${members.data.members.length} 位成员`
                : "工作区"}
            </p>
          </div>

          <nav
            aria-label="工作区"
            className="min-h-0 flex-1 overflow-y-auto px-3 pb-5 pt-1"
          >
            {groups.map((group) => (
              <div key={group.title} className="mt-4 first:mt-0">
                <p className="px-3 pb-1.5 text-[13px] font-medium text-[#91a7ae]">
                  {group.title}
                </p>
                <ul>
                  {group.items.map((item) => {
                    const active = isActive(pathname, item);
                    const count = countFor(item);
                    const status = statusFor(item);
                    return (
                      <li key={item.href}>
                        <Link
                          href={item.href}
                          onClick={() => setDrawerOpen(false)}
                          aria-current={active ? "page" : undefined}
                          className={
                            active
                              ? "relative flex min-h-9 items-center gap-2 rounded-[8px] bg-[#d9ebe8] px-3 py-[7px] text-sm font-semibold text-[#123f45] transition-colors"
                              : "relative flex min-h-9 items-center gap-2 rounded-[8px] px-3 py-[7px] text-sm font-medium text-[#c1cfd3] transition-colors hover:translate-x-0.5 hover:bg-[#203740] hover:text-white"
                          }
                        >
                          {active ? (
                            <span
                              aria-hidden="true"
                              className="h-1.5 w-1.5 shrink-0 rounded-full bg-ember"
                            />
                          ) : null}
                          <span className="min-w-0 flex-1">{item.label}</span>
                          {status ? (
                            <span
                              className={`inline-flex items-center gap-1.5 whitespace-nowrap text-[13px] ${
                                active ? "text-[#315c61]" : "text-[#a9babf]"
                              }`}
                            >
                              <span
                                aria-hidden="true"
                                className={`h-[7px] w-[7px] rounded-full ${status.dot}`}
                              />
                              {status.label}
                            </span>
                          ) : count && count > 0 ? (
                            <span
                              className={`min-w-[22px] rounded-full px-1.5 text-center text-[13px] leading-5 ${
                                item.href.endsWith("/inbox")
                                  ? "bg-[#b8e0d9] text-[#153d43]"
                                  : "bg-[#314850] text-[#dce7e9]"
                              }`}
                            >
                              {count > 99 ? "99+" : count}
                            </span>
                          ) : null}
                        </Link>
                      </li>
                    );
                  })}
                </ul>
              </div>
            ))}
          </nav>

          <div className="bg-[#13262d] px-5 pb-[18px] pt-4">
            <div className="flex items-center gap-2.5">
              <span className="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-[#d4e3e5] text-[13px] font-semibold text-[#26444d]">
                {me.data.user.display_name.slice(0, 1)}
              </span>
              <div className="min-w-0">
                <p className="text-sm font-semibold">
                  {me.data.user.display_name}
                </p>
                <p className="truncate text-[13px] text-slate-muted">
                  {me.data.user.email}
                </p>
              </div>
            </div>
            <div className="mt-3 flex flex-wrap items-center gap-x-3.5 gap-y-1">
              <Link
                href="/account"
                className="text-[13px] text-[#9fb1b7] hover:text-white"
              >
                账号设置
              </Link>
              <button
                type="button"
                onClick={signOut}
                disabled={signingOut}
                className="text-[13px] text-[#9fb1b7] hover:text-white disabled:opacity-60"
              >
                {signingOut ? "正在退出…" : "退出登录"}
              </button>
            </div>
            <div className="mt-2 flex flex-wrap gap-3 text-[12px] text-[#7e949a]">
              <Link href="/status" className="hover:text-white">
                状态
              </Link>
              <Link href="/privacy" className="hover:text-white">
                隐私
              </Link>
              <Link href="/terms" className="hover:text-white">
                条款
              </Link>
              <Link href="/support" className="hover:text-white">
                支持
              </Link>
            </div>
          </div>
        </aside>

        <div className="flex min-w-0 flex-col">
          <header className="sticky top-0 z-20 flex min-h-[68px] items-center gap-3 bg-paper-raised px-8 py-3 max-lg:min-h-[62px] max-lg:px-5 max-sm:px-3">
            <div className="flex min-w-0 flex-1 items-center gap-2">
              <button
                type="button"
                onClick={() => setDrawerOpen(true)}
                aria-label="打开导航"
                aria-expanded={drawerOpen}
                className="inline-flex h-10 w-10 items-center justify-center rounded-[10px] text-ink-muted hover:bg-paper-deep hover:text-ink lg:hidden"
              >
                <svg
                  aria-hidden="true"
                  viewBox="0 0 24 24"
                  className="h-5 w-5"
                  fill="none"
                  stroke="currentColor"
                  strokeWidth="1.8"
                  strokeLinecap="round"
                >
                  <path d="M4 6h16M4 12h16M4 18h16" />
                </svg>
              </button>
              <nav
                aria-label="面包屑"
                className="flex min-w-0 items-center gap-2 text-[13px] text-ink-muted"
              >
                <Link href={`/w/${slug}`} className="hover:text-ember-strong">
                  {membership.workspace_name}
                </Link>
                <span aria-hidden="true" className="text-[#9aabb1]">
                  /
                </span>
                <span className="truncate font-semibold text-ink">
                  {isIssueDetail ? "任务详情" : activeItem.label}
                </span>
              </nav>
            </div>
            <div className="flex items-center gap-2.5 max-sm:gap-1">
              <WorkspaceSearch
                slug={slug}
                issues={issues.data?.issues ?? []}
                members={members.data?.members ?? []}
                knowledge={knowledge.data?.entries ?? []}
              />
              <span className="lg:hidden">
                <NotificationBell slug={slug} />
              </span>
              <span className="inline-flex items-center gap-1.5 rounded-full bg-paper-deep px-2.5 py-1 text-[13px] font-medium text-[#52636a] max-sm:hidden">
                <span className="inline-flex h-7 w-7 items-center justify-center rounded-full bg-[#d4e3e5] text-[12px] font-semibold text-[#26444d]">
                  {me.data.user.display_name.slice(0, 1)}
                </span>
                {me.data.user.display_name} · {roleLabel(membership.role)}
              </span>
            </div>
          </header>

          <main
            id="workspace-main"
            className="mx-auto w-full max-w-[1520px] px-8 pb-[110px] pt-9 max-lg:px-6 max-sm:px-3.5"
          >
            <EmailVerificationBanner user={me.data.user} />
            {children}
          </main>
        </div>
      </div>
    </ProductFrame>
  );
}
