"use client";

import { keepPreviousData, useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { nextPage } from "@/lib/every-page";
import { useCurrentWorkspace, workspaceScopedKey } from "@/lib/workspace/hooks";
import { vaultAccessService, type GrantFilters, type GrantSort } from "@/services/vault-access";

/**
 * Access review hooks (Slice 3.4). Keys live under ["ws", id, "vaults",
 * "access", …], so granting, changing and revoking refresh them.
 */

/** Live grants, by person or by vault, a page at a time. */
export function useGrants(filters: GrantFilters, sort: GrantSort) {
  const { current } = useCurrentWorkspace();
  return useInfiniteQuery({
    queryKey: workspaceScopedKey(current?.id, "vaults", "access", "overview", filters, sort),
    queryFn: ({ pageParam }) => vaultAccessService.overview(filters, sort, pageParam),
    initialPageParam: 1,
    getNextPageParam: ({ meta }) => nextPage(meta),
    enabled: !!current?.id,
    placeholderData: keepPreviousData,
  });
}

export function useMyAccess() {
  const { current } = useCurrentWorkspace();
  return useQuery({
    queryKey: workspaceScopedKey(current?.id, "vaults", "access", "mine"),
    queryFn: () => vaultAccessService.mine(),
    enabled: !!current?.id,
  });
}
