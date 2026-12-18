"use client";

import { useQuery } from "@tanstack/react-query";
import { useCurrentWorkspace, workspaceScopedKey } from "@/lib/workspace/hooks";
import { dashboardService } from "@/services/dashboard";

/** The dashboard's counts; refreshed once a minute while it's open. */
export function useDashboardSummary() {
  const { current } = useCurrentWorkspace();
  return useQuery({
    queryKey: workspaceScopedKey(current?.id, "dashboard"),
    queryFn: () => dashboardService.summary(),
    enabled: !!current,
    refetchInterval: 60_000,
  });
}
