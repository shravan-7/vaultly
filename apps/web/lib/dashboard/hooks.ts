"use client";

import { useQuery } from "@tanstack/react-query";
import { useCurrentWorkspace, workspaceScopedKey } from "@/lib/workspace/hooks";
import { dashboardService } from "@/services/dashboard";

/**
 * The dashboard's counts; refreshed once a minute while it's open. They
 * summarize many pages, so instead of every mutation invalidating them,
 * they're always fetched afresh when the dashboard opens: coming back
 * after approving a request or adding a secret never shows the old number.
 */
export function useDashboardSummary() {
  const { current } = useCurrentWorkspace();
  return useQuery({
    queryKey: workspaceScopedKey(current?.id, "dashboard"),
    queryFn: () => dashboardService.summary(),
    enabled: !!current,
    refetchInterval: 60_000,
    staleTime: 0,
    refetchOnMount: "always",
  });
}

/** What needs doing, and how the secrets are kept: afresh each visit too. */
export function useDashboardAttention() {
  const { current } = useCurrentWorkspace();
  return useQuery({
    queryKey: workspaceScopedKey(current?.id, "dashboard", "attention"),
    queryFn: () => dashboardService.attention(),
    enabled: !!current,
    refetchInterval: 5 * 60_000,
    staleTime: 0,
    refetchOnMount: "always",
  });
}
