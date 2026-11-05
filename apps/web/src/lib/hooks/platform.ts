"use client";

import { useQuery } from "@tanstack/react-query";
import { apiFetch } from "@/lib/api/client";
import type {
  AutopilotsResponse,
  CitationsResponse,
  IntegrationsResponse,
  IssueLinksResponse,
  KnowledgeResponse,
  PlaybooksResponse,
  SkillsResponse,
  SquadsResponse,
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

export function useKnowledge(slug: string, query: string) {
  return useQuery({
    queryKey: ["knowledge", slug, query],
    queryFn: () =>
      apiFetch<KnowledgeResponse>(
        workspacePath(
          slug,
          `/knowledge?limit=50${query ? `&query=${encodeURIComponent(query)}` : ""}`,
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
