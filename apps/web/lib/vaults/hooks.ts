"use client";

import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { WORKSPACES_QUERY_KEY } from "@/lib/workspace/resolve";
import { useCurrentWorkspace, workspaceScopedKey } from "@/lib/workspace/hooks";
import { vaultService, type VaultInput } from "@/services/vaults";

/**
 * Vault data hooks. Every key is workspace-scoped (["ws", id, "vaults", …]),
 * so switching workspace never shows another workspace's vaults, and each
 * mutation refreshes the workspace list's counts too.
 */

/** Large enough to list every vault on one page for any realistic workspace. */
export const VAULT_PAGE_SIZE = 100;

export function useVaults(search: string) {
  const { current } = useCurrentWorkspace();
  const workspaceId = current?.id;
  return useQuery({
    queryKey: workspaceScopedKey(workspaceId, "vaults", "list", search),
    queryFn: () => vaultService.list({ search, perPage: VAULT_PAGE_SIZE }),
    enabled: !!workspaceId,
    placeholderData: keepPreviousData,
  });
}

export function useVault(id: string) {
  const { current } = useCurrentWorkspace();
  const workspaceId = current?.id;
  return useQuery({
    queryKey: workspaceScopedKey(workspaceId, "vaults", "detail", id),
    queryFn: () => vaultService.get(id),
    enabled: !!workspaceId,
    retry: false,
  });
}

function useInvalidateVaults() {
  const queryClient = useQueryClient();
  const { current } = useCurrentWorkspace();
  return async () => {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: workspaceScopedKey(current?.id, "vaults") }),
      queryClient.invalidateQueries({ queryKey: WORKSPACES_QUERY_KEY }),
    ]);
  };
}

export function useCreateVault() {
  const invalidate = useInvalidateVaults();
  return useMutation({
    mutationFn: (input: VaultInput) => vaultService.create(input),
    onSuccess: invalidate,
  });
}

export function useUpdateVault() {
  const invalidate = useInvalidateVaults();
  return useMutation({
    mutationFn: ({ id, patch }: { id: string; patch: Partial<VaultInput> }) =>
      vaultService.update(id, patch),
    onSuccess: invalidate,
  });
}

export function useDeleteVault() {
  const invalidate = useInvalidateVaults();
  return useMutation({
    mutationFn: (id: string) => vaultService.remove(id),
    onSuccess: invalidate,
  });
}
