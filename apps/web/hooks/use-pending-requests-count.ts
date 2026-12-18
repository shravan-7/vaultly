"use client";

import { useQuery } from "@tanstack/react-query";
import { useSession } from "@/lib/auth";
import { useCurrentWorkspace, workspaceScopedKey } from "@/lib/workspace/hooks";
import { accessRequestService } from "@/services/access-requests";

/**
 * Pending access-request count for the effective workspace — the number
 * the Access requests badge carries. Admins and owners see the whole
 * queue; members see their own pending submissions. Refreshes once a
 * minute while the shell is mounted. While the count is in flight the
 * caller can tell, so a gauge never shows a confident zero it does not
 * have yet.
 */
export function usePendingRequestsCount(enabled: boolean) {
  const { isAuthenticated } = useSession();
  const { current } = useCurrentWorkspace();

  const { data, isPending } = useQuery({
    // Keyed by workspace so switching refetches the right queue.
    queryKey: workspaceScopedKey(current?.id, "access-requests", "pending"),
    queryFn: () => accessRequestService.list({ status: "pending", perPage: 1 }),
    enabled: enabled && isAuthenticated,
    refetchInterval: 60_000,
    select: (response) => response.meta?.total ?? 0,
  });

  return { count: data ?? 0, isPending: isPending && data === undefined };
}
