"use client";

import { useQuery } from "@tanstack/react-query";
import { apiFetch } from "@/lib/api/client";
import type {
  AdaptersResponse,
  ChatMessagesResponse,
  ChatSession,
  ChatSessionsResponse,
  ChannelsResponse,
  CreateChatMessageResponse,
  DeviceSessionsResponse,
  EmbeddingStatus,
  GitHubRepositoriesResponse,
  GitHubStatus,
  InvocationsResponse,
  IssueListResponse,
  Organization,
  OrganizationMembersResponse,
  OrganizationsResponse,
  OrgDomainsResponse,
  OrgEntitlements,
  OrgSSOStatus,
  OrgSubscription,
  OrgUsage,
  PersonalTokensResponse,
  Project,
  ProjectListResponse,
  ProjectRepositoriesResponse,
  PullRequestsResponse,
  Repository,
  RuntimeDetail,
  StorageStatus,
  TriggerEndpointsResponse,
  WorkspaceAdaptersResponse,
  WorkspacesResponse,
} from "@/lib/api/types";

function workspacePath(slug: string, suffix: string) {
  return `/api/workspaces/${encodeURIComponent(slug)}${suffix}`;
}

export function useTriggers(slug: string) {
  return useQuery({
    queryKey: ["triggers", slug],
    queryFn: () =>
      apiFetch<TriggerEndpointsResponse>(
        workspacePath(slug, "/trigger-endpoints"),
      ),
  });
}

export function useChannels(slug: string) {
  return useQuery({
    queryKey: ["channels", slug],
    queryFn: () => apiFetch<ChannelsResponse>(workspacePath(slug, "/channels")),
  });
}

export function useAdapterCatalog() {
  return useQuery({
    queryKey: ["adapters", "catalog"],
    queryFn: () => apiFetch<AdaptersResponse>("/api/adapters"),
    staleTime: 60_000,
  });
}

export function useWorkspaceAdapters(slug: string) {
  return useQuery({
    queryKey: ["adapters", slug],
    queryFn: () =>
      apiFetch<WorkspaceAdaptersResponse>(workspacePath(slug, "/adapters")),
    refetchInterval: 15_000,
  });
}

export function useRuntimeDetail(
  slug: string,
  runtimeId: string | null,
  refetchInterval = 15_000,
) {
  return useQuery({
    queryKey: ["runtime", slug, runtimeId],
    queryFn: () =>
      apiFetch<RuntimeDetail>(
        workspacePath(slug, `/runtimes/${encodeURIComponent(runtimeId ?? "")}`),
      ),
    enabled: Boolean(runtimeId),
    refetchInterval,
  });
}

export function useProjects(slug: string, status = "active") {
  return useQuery({
    queryKey: ["projects", slug, status],
    queryFn: () =>
      apiFetch<ProjectListResponse>(
        workspacePath(
          slug,
          `/projects${status ? `?status=${encodeURIComponent(status)}` : ""}`,
        ),
      ),
  });
}

export function useProject(slug: string, projectId: string) {
  return useQuery({
    queryKey: ["project", slug, projectId],
    queryFn: () =>
      apiFetch<Project>(
        workspacePath(slug, `/projects/${encodeURIComponent(projectId)}`),
      ),
    enabled: Boolean(projectId),
  });
}

export function useProjectRepositories(slug: string, projectId: string) {
  return useQuery({
    queryKey: ["project-repositories", slug, projectId],
    queryFn: () =>
      apiFetch<ProjectRepositoriesResponse>(
        workspacePath(
          slug,
          `/projects/${encodeURIComponent(projectId)}/repositories`,
        ),
      ),
    enabled: Boolean(projectId),
  });
}

export function useProjectIssues(slug: string, projectId: string) {
  return useQuery({
    queryKey: ["project-issues", slug, projectId],
    queryFn: () =>
      apiFetch<IssueListResponse>(
        workspacePath(
          slug,
          `/projects/${encodeURIComponent(projectId)}/issues?limit=50`,
        ),
      ),
    enabled: Boolean(projectId),
  });
}

export function useRepository(slug: string, repositoryId: string) {
  return useQuery({
    queryKey: ["repository", slug, repositoryId],
    queryFn: () =>
      apiFetch<Repository>(
        workspacePath(
          slug,
          `/repositories/${encodeURIComponent(repositoryId)}`,
        ),
      ),
    enabled: Boolean(repositoryId),
  });
}

export function useGitHubStatus(slug: string) {
  return useQuery({
    queryKey: ["github", slug],
    queryFn: () => apiFetch<GitHubStatus>(workspacePath(slug, "/vcs/github")),
  });
}

export function useGitHubRepositories(
  slug: string,
  query: string,
  enabled = true,
) {
  return useQuery({
    queryKey: ["github-repositories", slug, query],
    queryFn: () =>
      apiFetch<GitHubRepositoriesResponse>(
        workspacePath(
          slug,
          `/vcs/github/repositories${query ? `?query=${encodeURIComponent(query)}` : ""}`,
        ),
      ),
    enabled,
  });
}

export function usePullRequests(slug: string, issueId: string) {
  return useQuery({
    queryKey: ["pull-requests", slug, issueId],
    queryFn: () =>
      apiFetch<PullRequestsResponse>(
        workspacePath(
          slug,
          `/issues/${encodeURIComponent(issueId)}/pull-requests`,
        ),
      ),
    enabled: Boolean(issueId),
  });
}

export function useChats(slug: string) {
  return useQuery({
    queryKey: ["chats", slug],
    queryFn: () =>
      apiFetch<ChatSessionsResponse>(
        workspacePath(slug, "/chats?include_archived=false"),
      ),
    refetchInterval: 15_000,
  });
}

export function useChat(slug: string, chatId: string) {
  return useQuery({
    queryKey: ["chat", slug, chatId],
    queryFn: () =>
      apiFetch<ChatSession>(
        workspacePath(slug, `/chats/${encodeURIComponent(chatId)}`),
      ),
    enabled: Boolean(chatId),
  });
}

export function useChatMessages(slug: string, chatId: string) {
  return useQuery({
    queryKey: ["chat-messages", slug, chatId],
    queryFn: () =>
      apiFetch<ChatMessagesResponse>(
        workspacePath(
          slug,
          `/chats/${encodeURIComponent(chatId)}/messages?limit=100`,
        ),
      ),
    enabled: Boolean(chatId),
    refetchInterval: 2_000,
  });
}

export function usePersonalTokens() {
  return useQuery({
    queryKey: ["personal-tokens"],
    queryFn: () => apiFetch<PersonalTokensResponse>("/api/me/tokens"),
  });
}

export function useDevices() {
  return useQuery({
    queryKey: ["devices"],
    queryFn: () => apiFetch<DeviceSessionsResponse>("/api/me/devices"),
  });
}

export function useStorageStatus(slug: string, enabled = true) {
  return useQuery({
    queryKey: ["storage", slug],
    queryFn: () => apiFetch<StorageStatus>(workspacePath(slug, "/storage")),
    enabled,
  });
}

export function useKnowledgeIndexStatus(slug: string) {
  return useQuery({
    queryKey: ["knowledge-index", slug],
    queryFn: () =>
      apiFetch<EmbeddingStatus>(workspacePath(slug, "/knowledge/index-status")),
    refetchInterval: 10_000,
  });
}

export function useOrganizations(enabled = true) {
  return useQuery({
    queryKey: ["organizations"],
    queryFn: () => apiFetch<OrganizationsResponse>("/api/orgs"),
    enabled,
  });
}

export function useOrganization(org: string) {
  return useQuery({
    queryKey: ["organization", org],
    queryFn: () =>
      apiFetch<Organization>(`/api/orgs/${encodeURIComponent(org)}`),
    enabled: Boolean(org),
  });
}

export function useOrganizationMembers(org: string) {
  return useQuery({
    queryKey: ["organization-members", org],
    queryFn: () =>
      apiFetch<OrganizationMembersResponse>(
        `/api/orgs/${encodeURIComponent(org)}/members`,
      ),
    enabled: Boolean(org),
  });
}

export function useOrganizationWorkspaces(org: string) {
  return useQuery({
    queryKey: ["organization-workspaces", org],
    queryFn: () =>
      apiFetch<WorkspacesResponse>(
        `/api/orgs/${encodeURIComponent(org)}/workspaces`,
      ),
    enabled: Boolean(org),
  });
}

export function useOrganizationSSO(org: string) {
  return useQuery({
    queryKey: ["organization-sso", org],
    queryFn: () =>
      apiFetch<OrgSSOStatus>(`/api/orgs/${encodeURIComponent(org)}/sso/oidc`),
    enabled: Boolean(org),
  });
}

export function useOrganizationDomains(org: string) {
  return useQuery({
    queryKey: ["organization-domains", org],
    queryFn: () =>
      apiFetch<OrgDomainsResponse>(
        `/api/orgs/${encodeURIComponent(org)}/domains`,
      ),
    enabled: Boolean(org),
  });
}

export function useOrganizationSubscription(org: string) {
  return useQuery({
    queryKey: ["organization-subscription", org],
    queryFn: () =>
      apiFetch<OrgSubscription>(
        `/api/orgs/${encodeURIComponent(org)}/subscription`,
      ),
    enabled: Boolean(org),
  });
}

export function useOrganizationEntitlements(org: string) {
  return useQuery({
    queryKey: ["organization-entitlements", org],
    queryFn: () =>
      apiFetch<OrgEntitlements>(
        `/api/orgs/${encodeURIComponent(org)}/entitlements`,
      ),
    enabled: Boolean(org),
  });
}

export function useOrganizationUsage(org: string) {
  return useQuery({
    queryKey: ["organization-usage", org],
    queryFn: () =>
      apiFetch<OrgUsage>(`/api/orgs/${encodeURIComponent(org)}/usage`),
    enabled: Boolean(org),
  });
}

export function useInvocations(slug: string, issueId?: string) {
  return useQuery({
    queryKey: ["invocations", slug, issueId ?? "all"],
    queryFn: () =>
      apiFetch<InvocationsResponse>(
        workspacePath(
          slug,
          `/invocations?limit=50${issueId ? `&issue_id=${encodeURIComponent(issueId)}` : ""}`,
        ),
      ),
    refetchInterval: 5_000,
  });
}

export type { CreateChatMessageResponse };
