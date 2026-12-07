"use client";

import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useCurrentWorkspace, workspaceScopedKey } from "@/lib/workspace/hooks";
import { vaultAccessService, type GrantFilters } from "@/services/vault-access";

/**
 * Access review hooks (Slice 3.4). Keys live under ["ws", id, "vaults",
 * "access", …], so granting, changing and revoking refresh them.
 */

export function useAccessOverview(filters: GrantFilters, page: number, enabled = true) {
  const { current } = useCurrentWorkspace();
  return useQuery({
    queryKey: workspaceScopedKey(current?.id, "vaults", "access", "overview", filters, page),
    queryFn: () => vaultAccessService.overview(filters, page),
    enabled: !!current?.id && enabled,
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
