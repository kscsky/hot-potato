"use client";

import { useQuery } from "@tanstack/react-query";
import { apiFetch } from "@/lib/api/client";
import type { PublicConfig } from "@/lib/api/types";

export function usePublicConfig() {
  return useQuery({
    queryKey: ["public-config"],
    queryFn: () => apiFetch<PublicConfig>("/api/public-config"),
    staleTime: 5 * 60_000,
    retry: false,
  });
}
