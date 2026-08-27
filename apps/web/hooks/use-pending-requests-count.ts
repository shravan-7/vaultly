"use client";

import { useQuery } from "@tanstack/react-query";
import { useSession } from "@/lib/auth";
import { accessRequestService } from "@/services/access-requests";

/**
 * Pending access-request count for the effective workspace — the number
 * the Access requests badge carries. Admins and owners see the whole
 * queue; members see their own pending submissions. Refreshes once a
 * minute while the shell is mounted; falls back to 0 (no badge) until a
 * workspace resolves or the fetch succeeds.
 */
export function usePendingRequestsCount(enabled: boolean) {
  const { isAuthenticated } = useSession();

  const { data } = useQuery({
    queryKey: ["access-requests", "pending"],
    queryFn: () => accessRequestService.list({ status: "pending", perPage: 1 }),
    enabled: enabled && isAuthenticated,
    refetchInterval: 60_000,
    select: (response) => response.meta?.total ?? 0,
  });

  return data ?? 0;
}
