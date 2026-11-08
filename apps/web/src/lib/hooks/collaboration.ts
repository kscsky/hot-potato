"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect } from "react";
import { API_BASE_URL, apiFetch } from "@/lib/api/client";
import type {
  CommentsResponse,
  InboxResponse,
  NotificationsResponse,
} from "@/lib/api/types";

export function useComments(slug: string, issueId: string, enabled = true) {
  return useQuery({
    queryKey: ["comments", slug, issueId],
    queryFn: () =>
      apiFetch<CommentsResponse>(
        `/api/workspaces/${encodeURIComponent(slug)}/issues/${encodeURIComponent(issueId)}/comments?limit=50`,
      ),
    enabled,
    staleTime: 10_000,
  });
}

export function useInbox(slug: string, enabled = true) {
  return useQuery({
    queryKey: ["inbox", slug],
    queryFn: () =>
      apiFetch<InboxResponse>(
        `/api/workspaces/${encodeURIComponent(slug)}/inbox`,
      ),
    enabled: enabled && Boolean(slug),
    staleTime: 10_000,
  });
}

export function useNotifications(slug: string, enabled = true) {
  return useQuery({
    queryKey: ["notifications", slug],
    queryFn: () =>
      apiFetch<NotificationsResponse>(
        `/api/me/notifications?workspace_id=${encodeURIComponent(slug)}&limit=12`,
      ),
    enabled: enabled && Boolean(slug),
    staleTime: 15_000,
  });
}

export function useUserEvents(slug: string) {
  const queryClient = useQueryClient();

  useEffect(() => {
    const source = new EventSource(`${API_BASE_URL}/api/me/events`, {
      withCredentials: true,
    });
    source.onmessage = () => {
      void queryClient.invalidateQueries({ queryKey: ["notifications", slug] });
      void queryClient.invalidateQueries({ queryKey: ["inbox", slug] });
    };
    return () => source.close();
  }, [slug, queryClient]);
}
