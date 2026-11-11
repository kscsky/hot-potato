"use client";

import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { API_BASE_URL } from "@/lib/api/client";
import type { IssueDetail } from "@/lib/api/types";

type StreamStatus = "connecting" | "live" | "reconnecting";

export function useIssueEvents(
  slug: string,
  issueId: string,
  enabled = true,
): StreamStatus {
  const queryClient = useQueryClient();
  const [status, setStatus] = useState<StreamStatus>("connecting");

  useEffect(() => {
    if (!enabled) return;
    const url = `${API_BASE_URL}/api/workspaces/${encodeURIComponent(slug)}/issues/${encodeURIComponent(issueId)}/events`;
    const source = new EventSource(url, { withCredentials: true });

    source.onopen = () => setStatus("live");
    source.onerror = () => setStatus("reconnecting");
    source.onmessage = (event) => {
      let parsed: { type?: string; payload?: unknown };
      try {
        parsed = JSON.parse(event.data);
      } catch {
        return;
      }
      if (parsed.type === "snapshot") {
        const payload = parsed.payload as IssueDetail | undefined;
        if (payload?.issue) {
          queryClient.setQueryData(["issue", slug, issueId], payload);
        }
        return;
      }
      if (parsed.type?.startsWith("clarification.")) {
        void queryClient.invalidateQueries({
          queryKey: ["clarification", slug, issueId],
        });
      }
      void queryClient.invalidateQueries({
        queryKey: ["issue", slug, issueId],
      });
      void queryClient.invalidateQueries({ queryKey: ["issues", slug] });
      void queryClient.invalidateQueries({
        queryKey: ["comments", slug, issueId],
      });
    };

    return () => {
      source.close();
      setStatus("connecting");
    };
  }, [slug, issueId, enabled, queryClient]);

  return status;
}
