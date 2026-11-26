"use client";

import { useQuery } from "@tanstack/react-query";
import { apiFetch } from "@/lib/api/client";
import type {
  KnowledgeCitationsResponse,
  KnowledgeModelProfilesResponse,
} from "@/lib/api/types";

function workspacePath(slug: string, suffix: string) {
  return `/api/workspaces/${encodeURIComponent(slug)}${suffix}`;
}

export function useKnowledgeModelProfiles(slug: string) {
  return useQuery({
    queryKey: ["knowledge-models", slug],
    queryFn: () =>
      apiFetch<KnowledgeModelProfilesResponse>(
        workspacePath(slug, "/knowledge/model-profiles"),
      ),
    staleTime: 5_000,
  });
}

export function useKnowledgeCitations(slug: string, entryID: string | null) {
  return useQuery({
    queryKey: ["knowledge-citations", slug, entryID],
    queryFn: () =>
      apiFetch<KnowledgeCitationsResponse>(
        workspacePath(
          slug,
          `/knowledge/entries/${encodeURIComponent(entryID ?? "")}/citations`,
        ),
      ),
    enabled: Boolean(entryID),
  });
}
