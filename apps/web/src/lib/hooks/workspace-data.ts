"use client";

import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { apiFetch } from "@/lib/api/client";
import type {
  Agent,
  AgentActivity,
  AgentsResponse,
  InvocationEventsResponse,
  IssueDetail,
  IssueListResponse,
  MembersResponse,
  RunEventsResponse,
  RuntimesResponse,
} from "@/lib/api/types";

function workspacePath(slug: string, suffix: string) {
  return `/api/workspaces/${encodeURIComponent(slug)}${suffix}`;
}

export function useAgents(slug: string) {
  return useQuery({
    queryKey: ["agents", slug],
    queryFn: () => apiFetch<AgentsResponse>(workspacePath(slug, "/agents")),
  });
}

export function useAgent(slug: string, agentId: string) {
  return useQuery({
    queryKey: ["agent", slug, agentId],
    queryFn: () =>
      apiFetch<Agent>(
        workspacePath(slug, `/agents/${encodeURIComponent(agentId)}`),
      ),
    enabled: Boolean(agentId),
  });
}

export function useAgentActivity(slug: string, agentId: string) {
  return useQuery({
    queryKey: ["agent-activity", slug, agentId],
    queryFn: () =>
      apiFetch<AgentActivity>(
        workspacePath(slug, `/agents/${encodeURIComponent(agentId)}/activity`),
      ),
    enabled: Boolean(slug && agentId),
    refetchInterval: 15_000,
  });
}

export function useRuntimes(slug: string, enabled = true) {
  return useQuery({
    queryKey: ["runtimes", slug],
    queryFn: () => apiFetch<RuntimesResponse>(workspacePath(slug, "/runtimes")),
    enabled: enabled && Boolean(slug),
    refetchInterval: 10_000,
  });
}

export function useRunEvents(
  slug: string,
  runId: string | null | undefined,
  active: boolean,
) {
  return useQuery({
    queryKey: ["run-events", slug, runId],
    queryFn: () =>
      apiFetch<RunEventsResponse>(
        workspacePath(
          slug,
          `/runs/${encodeURIComponent(runId ?? "")}/events?after=0&limit=500`,
        ),
      ),
    enabled: Boolean(runId),
    refetchInterval: active ? 2_000 : false,
    staleTime: 0,
  });
}

export function useInvocationEvents(
  slug: string,
  invocationId: string | null | undefined,
  active: boolean,
) {
  return useQuery({
    queryKey: ["invocation-events", slug, invocationId],
    queryFn: () =>
      apiFetch<InvocationEventsResponse>(
        workspacePath(
          slug,
          `/invocations/${encodeURIComponent(invocationId ?? "")}/events?after=0&limit=500`,
        ),
      ),
    enabled: Boolean(invocationId),
    refetchInterval: active ? 2_000 : false,
    staleTime: 0,
  });
}

export function useMembers(slug: string) {
  return useQuery({
    queryKey: ["members", slug],
    queryFn: () => apiFetch<MembersResponse>(workspacePath(slug, "/members")),
  });
}

export function useIssue(slug: string, issueId: string) {
  return useQuery({
    queryKey: ["issue", slug, issueId],
    queryFn: () =>
      apiFetch<IssueDetail>(
        workspacePath(slug, `/issues/${encodeURIComponent(issueId)}`),
      ),
    staleTime: 10_000,
  });
}

export function useDashboardIssues(slug: string, enabled = true) {
  return useQuery({
    queryKey: ["issues", slug, "dashboard"],
    queryFn: () =>
      apiFetch<IssueListResponse>(workspacePath(slug, "/issues?limit=50")),
    enabled: enabled && Boolean(slug),
    staleTime: 10_000,
  });
}

export function useIssueList(slug: string) {
  return useInfiniteQuery({
    queryKey: ["issues", slug, "list"],
    initialPageParam: null as string | null,
    queryFn: ({ pageParam }) => {
      const suffix = pageParam
        ? `/issues?limit=20&cursor=${encodeURIComponent(pageParam)}`
        : "/issues?limit=20";
      return apiFetch<IssueListResponse>(workspacePath(slug, suffix));
    },
    getNextPageParam: (lastPage) => lastPage.next_cursor ?? undefined,
  });
}
