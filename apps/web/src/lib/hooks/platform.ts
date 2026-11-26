"use client";

import { useQueries, useQuery } from "@tanstack/react-query";
import { apiFetch } from "@/lib/api/client";
import type {
  AutopilotsResponse,
  CitationsResponse,
  IntegrationsResponse,
  IssueLinksResponse,
  KnowledgeResponse,
  PlaybooksResponse,
  RepositoriesResponse,
  RepositoryStatus,
  ArtifactsResponse,
  AttachmentsResponse,
  SkillsResponse,
  SquadsResponse,
  UsageResponse,
  Workspace,
  MCPServersResponse,
} from "@/lib/api/types";

function workspacePath(slug: string, suffix: string) {
  return `/api/workspaces/${encodeURIComponent(slug)}${suffix}`;
}

export function useSquads(slug: string) {
  return useQuery({
    queryKey: ["squads", slug],
    queryFn: () => apiFetch<SquadsResponse>(workspacePath(slug, "/squads")),
  });
}

export function usePlaybooks(slug: string) {
  return useQuery({
    queryKey: ["playbooks", slug],
    queryFn: () =>
      apiFetch<PlaybooksResponse>(workspacePath(slug, "/playbooks")),
  });
}

export function useKnowledge(
  slug: string,
  query: string,
  mode = "hybrid",
  status = "all",
) {
  return useQuery({
    queryKey: ["knowledge", slug, query, mode, status],
    queryFn: () =>
      apiFetch<KnowledgeResponse>(
        workspacePath(
          slug,
          `/knowledge?limit=100&mode=${encodeURIComponent(mode)}&status=${encodeURIComponent(status)}${query ? `&query=${encodeURIComponent(query)}` : ""}`,
        ),
      ),
    staleTime: 10_000,
  });
}

export function useSkills(slug: string) {
  return useQuery({
    queryKey: ["skills", slug],
    queryFn: () => apiFetch<SkillsResponse>(workspacePath(slug, "/skills")),
  });
}

export function useWorkspace(slug: string) {
  return useQuery({
    queryKey: ["workspace", slug],
    queryFn: () =>
      apiFetch<Workspace>(`/api/workspaces/${encodeURIComponent(slug)}`),
    enabled: Boolean(slug),
    staleTime: 30_000,
  });
}

export function useMCPServers(slug: string) {
  return useQuery({
    queryKey: ["mcp-servers", slug],
    queryFn: () =>
      apiFetch<MCPServersResponse>(workspacePath(slug, "/mcp-servers")),
    refetchInterval: 15_000,
  });
}

export function useUsage(slug: string, days: number) {
  return useQuery({
    queryKey: ["usage", slug, days],
    queryFn: () =>
      apiFetch<UsageResponse>(workspacePath(slug, `/usage?days=${days}`)),
    staleTime: 30_000,
  });
}

export function useAgentSkills(slug: string, agentId: string) {
  return useQuery({
    queryKey: ["agent-skills", slug, agentId],
    queryFn: () =>
      apiFetch<SkillsResponse>(
        workspacePath(slug, `/agents/${encodeURIComponent(agentId)}/skills`),
      ),
    enabled: Boolean(agentId),
  });
}

export function useAutopilots(slug: string) {
  return useQuery({
    queryKey: ["autopilots", slug],
    queryFn: () =>
      apiFetch<AutopilotsResponse>(workspacePath(slug, "/autopilots")),
  });
}

export function useIntegrations(slug: string) {
  return useQuery({
    queryKey: ["integrations", slug],
    queryFn: () =>
      apiFetch<IntegrationsResponse>(workspacePath(slug, "/integrations")),
  });
}

export function useIssueLinks(slug: string, issueId: string) {
  return useQuery({
    queryKey: ["issue-links", slug, issueId],
    queryFn: () =>
      apiFetch<IssueLinksResponse>(
        workspacePath(slug, `/issues/${encodeURIComponent(issueId)}/links`),
      ),
    staleTime: 30_000,
  });
}

export function useRunCitations(
  slug: string,
  runId: string | null | undefined,
) {
  return useQuery({
    queryKey: ["citations", slug, runId],
    queryFn: () =>
      apiFetch<CitationsResponse>(
        workspacePath(
          slug,
          `/runs/${encodeURIComponent(runId ?? "")}/citations`,
        ),
      ),
    enabled: Boolean(runId),
    staleTime: 30_000,
  });
}

export function useRepositories(slug: string) {
  return useQuery({
    queryKey: ["repositories", slug],
    queryFn: () =>
      apiFetch<RepositoriesResponse>(workspacePath(slug, "/repositories")),
  });
}

export function useRepositoryStatuses(slug: string, repositoryIds: string[]) {
  return useQueries({
    queries: repositoryIds.map((repositoryId) => ({
      queryKey: ["repository-status", slug, repositoryId],
      queryFn: () =>
        apiFetch<RepositoryStatus>(
          workspacePath(
            slug,
            `/repositories/${encodeURIComponent(repositoryId)}/status`,
          ),
        ),
      enabled: Boolean(slug && repositoryId),
      refetchInterval: 30_000,
    })),
  });
}

export function useRepositoryStatus(slug: string, repositoryId: string) {
  return useQuery({
    queryKey: ["repository-status", slug, repositoryId],
    queryFn: () =>
      apiFetch<RepositoryStatus>(
        workspacePath(
          slug,
          `/repositories/${encodeURIComponent(repositoryId)}/status`,
        ),
      ),
    enabled: Boolean(repositoryId),
    refetchInterval: 10_000,
  });
}

export function useIssueArtifacts(slug: string, issueId: string) {
  return useQuery({
    queryKey: ["artifacts", slug, issueId],
    queryFn: () =>
      apiFetch<ArtifactsResponse>(
        workspacePath(slug, `/issues/${encodeURIComponent(issueId)}/artifacts`),
      ),
    staleTime: 10_000,
  });
}

export function useIssueAttachments(slug: string, issueId: string) {
  return useQuery({
    queryKey: ["attachments", slug, issueId],
    queryFn: () =>
      apiFetch<AttachmentsResponse>(
        workspacePath(
          slug,
          `/issues/${encodeURIComponent(issueId)}/attachments`,
        ),
      ),
    staleTime: 10_000,
  });
}
