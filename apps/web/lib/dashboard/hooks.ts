import { keepPreviousData, useQuery } from "@tanstack/react-query";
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
    // The sidebar asks for these too (useNavCounts), a moment before the page.
    staleTime: 2_000,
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

/** The last days' activity. Another period keeps the chart until it's in. */
export function useDashboardActivity(days: number) {
  const { current } = useCurrentWorkspace();
  return useQuery({
    queryKey: workspaceScopedKey(current?.id, "dashboard", "activity", days),
    queryFn: () => dashboardService.activity(days),
    enabled: !!current,
    placeholderData: keepPreviousData,
  });
}

export function useDashboardUpcoming() {
  const { current } = useCurrentWorkspace();
  return useQuery({
    queryKey: workspaceScopedKey(current?.id, "dashboard", "upcoming"),
    queryFn: () => dashboardService.upcoming(),
    enabled: !!current,
    refetchOnMount: "always",
  });
}

/** What stands out. It reads 90 days of the log, so it's kept for a while. */
export function useDashboardInsights() {
  const { current } = useCurrentWorkspace();
  return useQuery({
    queryKey: workspaceScopedKey(current?.id, "insights"),
    queryFn: () => dashboardService.insights(),
    enabled: !!current,
    staleTime: 5 * 60_000,
  });
}
