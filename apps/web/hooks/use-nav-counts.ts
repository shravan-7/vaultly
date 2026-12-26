import { useQuery } from "@tanstack/react-query";
import { usePendingRequestsCount } from "@/hooks/use-pending-requests-count";
import { useCurrentWorkspace, workspaceScopedKey } from "@/lib/workspace/hooks";
import { can } from "@/lib/workspace/permissions";
import { dashboardService } from "@/services/dashboard";

/** What waits behind a destination, by its address: requests to decide, secrets about to expire. */
export function useNavCounts(): Record<string, number> {
  const { current } = useCurrentWorkspace();
  const { count: requests } = usePendingRequestsCount(can(current?.role, "manage_vault_access"));
  // The dashboard's own counts, under its key: asked once for both.
  const { data } = useQuery({
    queryKey: workspaceScopedKey(current?.id, "dashboard"),
    queryFn: () => dashboardService.summary(),
    enabled: !!current,
    refetchInterval: 60_000,
  });
  return { "/access-requests": requests, "/vaults/expiring": data?.expiringSoon ?? 0 };
}
