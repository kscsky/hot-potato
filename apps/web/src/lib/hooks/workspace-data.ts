"use client";

import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { apiFetch } from "@/lib/api/client";
import type {
  AgentsResponse,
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

export function useRuntimes(slug: string) {
  return useQuery({
    queryKey: ["runtimes", slug],
    queryFn: () => apiFetch<RuntimesResponse>(workspacePath(slug, "/runtimes")),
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

export function useDashboardIssues(slug: string) {
  return useQuery({
    queryKey: ["issues", slug, "dashboard"],
    queryFn: () =>
      apiFetch<IssueListResponse>(workspacePath(slug, "/issues?limit=50")),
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
