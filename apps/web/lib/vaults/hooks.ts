import {
  keepPreviousData,
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { WORKSPACES_QUERY_KEY } from "@/lib/workspace/resolve";
import { useCurrentWorkspace, workspaceScopedKey } from "@/lib/workspace/hooks";
import { vaultService, type VaultInput, type VaultSort } from "@/services/vaults";
import { vaultAccessService } from "@/services/vault-access";
import { everyPage } from "@/lib/every-page";
import type { Vault } from "@/types";

/**
 * Vault data hooks. Every key is workspace-scoped (["ws", id, "vaults", …]),
 * so switching workspace never shows another workspace's vaults, and each
 * mutation refreshes the workspace list's counts too.
 */

/** Large enough to list every vault on one page for any realistic workspace. */
const VAULT_PAGE_SIZE = 100;

/**
 * The registry's list with append pagination: pages stack until the meta's
 * total is reached, so no vault is silently unreachable past the first
 * page. `hasNextPage` drives a quiet "Show more" control.
 */
export function useVaultsPages(search: string, sort: VaultSort) {
  const { current } = useCurrentWorkspace();
  return useInfiniteQuery({
    queryKey: workspaceScopedKey(current?.id, "vaults", "pages", search, sort),
    queryFn: ({ pageParam }) =>
      vaultService.list({ search, sort, page: pageParam, perPage: VAULT_PAGE_SIZE }),
    initialPageParam: 1,
    getNextPageParam: (lastPage) =>
      lastPage.meta.page * lastPage.meta.perPage < lastPage.meta.total
        ? lastPage.meta.page + 1
        : undefined,
    enabled: !!current,
    placeholderData: keepPreviousData,
  });
}

export function useVaults(search: string, enabled = true) {
  const { current } = useCurrentWorkspace();
  const workspaceId = current?.id;
  return useQuery({
    queryKey: workspaceScopedKey(workspaceId, "vaults", "list", search),
    queryFn: () => vaultService.list({ search, perPage: VAULT_PAGE_SIZE }),
    enabled: !!workspaceId && enabled,
    placeholderData: keepPreviousData,
  });
}

/** Every vault the caller can see, however many: for pickers. */
export function useAllVaults(enabled = true) {
  const { current } = useCurrentWorkspace();
  return useQuery({
    queryKey: workspaceScopedKey(current?.id, "vaults", "all"),
    queryFn: () =>
      everyPage(async (page) => {
        const { vaults, meta } = await vaultService.list({ page, perPage: VAULT_PAGE_SIZE });
        return { items: vaults, meta };
      }),
    enabled: enabled && !!current,
  });
}

/** How many vaults the sidebar names. */
const SIDEBAR_VAULTS = 8;

/**
 * The vaults the sidebar names: the pinned ones, then those changed last,
 * listed by name within each so they don't trade places as they change.
 */
export function useSidebarVaults() {
  const { current } = useCurrentWorkspace();
  return useQuery({
    queryKey: workspaceScopedKey(current?.id, "vaults", "sidebar"),
    queryFn: () => vaultService.list({ sort: "changed", perPage: 40 }),
    enabled: !!current,
    select: ({ vaults, meta }) => ({ vaults: forSidebar(vaults), total: meta.total }),
  });
}

export function forSidebar(vaults: Vault[]): Vault[] {
  return vaults
    .filter((v) => v.access !== "none")
    .slice(0, SIDEBAR_VAULTS)
    .sort(
      (a, b) =>
        Number(b.pinned ?? false) - Number(a.pinned ?? false) || a.name.localeCompare(b.name),
    );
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

export function usePinVault() {
  const queryClient = useQueryClient();
  const { current } = useCurrentWorkspace();
  return useMutation({
    mutationFn: ({ id, pinned }: { id: string; pinned: boolean }) =>
      vaultService.setPin(id, pinned),
    onSuccess: () =>
      Promise.all(
        ["pages", "sidebar"].map((list) =>
          queryClient.invalidateQueries({
            queryKey: workspaceScopedKey(current?.id, "vaults", list),
          }),
        ),
      ),
  });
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

/** Who can open a vault: owners and admins only. */
export function useVaultAccess(id: string, enabled: boolean) {
  const { current } = useCurrentWorkspace();
  const workspaceId = current?.id;
  return useQuery({
    queryKey: workspaceScopedKey(workspaceId, "vaults", "access", id),
    queryFn: () => vaultService.access(id),
    enabled: !!workspaceId && enabled,
  });
}

/** Granting or revoking changes the vault's access list, and the share links revoked with it. */
function useInvalidateAccess() {
  const queryClient = useQueryClient();
  const { current } = useCurrentWorkspace();
  return async () => {
    await Promise.all([
      // The panel, the overview, and how many people each vault has.
      queryClient.invalidateQueries({ queryKey: workspaceScopedKey(current?.id, "vaults") }),
      queryClient.invalidateQueries({ queryKey: workspaceScopedKey(current?.id, "share-links") }),
    ]);
  };
}

export function useGrantMany() {
  const invalidate = useInvalidateAccess();
  return useMutation({
    mutationFn: (g: { userIds: string[]; vaultIds: string[]; expiresAt: string | null }) =>
      vaultAccessService.grantMany(g.userIds, g.vaultIds, g.expiresAt),
    onSuccess: invalidate,
  });
}

export function useChangeVaultAccess(id: string) {
  const invalidate = useInvalidateAccess();
  const queryClient = useQueryClient();
  const { current } = useCurrentWorkspace();
  return useMutation({
    mutationFn: ({ userId, expiresAt }: { userId: string; expiresAt: string | null }) =>
      vaultService.changeAccess(id, userId, expiresAt),
    onSuccess: async () => {
      await Promise.all([
        invalidate(),
        // The approved request that made the grant shows the new end.
        queryClient.invalidateQueries({
          queryKey: workspaceScopedKey(current?.id, "access-requests"),
        }),
      ]);
    },
  });
}

export function useRevokeVaultAccess(id: string) {
  const invalidate = useInvalidateAccess();
  return useMutation({
    mutationFn: (userId: string) => vaultService.revoke(id, userId),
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
