"use client";

import {
  keepPreviousData,
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { nextPage } from "@/lib/every-page";
import { byVault } from "@/lib/secrets/by-vault";
import { NO_FILTERS } from "@/lib/secrets/filters";
import { WORKSPACES_QUERY_KEY } from "@/lib/workspace/resolve";
import { useCurrentWorkspace, workspaceScopedKey } from "@/lib/workspace/hooks";
import { secretService } from "@/services/secrets";
import { trashService } from "@/services/trash";
import { vaultService } from "@/services/vaults";
import { workspaceService } from "@/services/workspaces";

const PAGE = 50;

/** Trashed secrets across the vaults the caller can open. */
export function useTrashedSecrets(search: string) {
  const { current } = useCurrentWorkspace();
  return useInfiniteQuery({
    queryKey: workspaceScopedKey(current?.id, "secrets", "trash", search),
    queryFn: ({ pageParam }) =>
      secretService.search({ ...NO_FILTERS, q: search, statuses: ["trashed"] }, pageParam, PAGE),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.nextCursor ?? undefined,
    enabled: !!current,
    placeholderData: keepPreviousData,
  });
}

/** Deleted vaults, last deleted first (owner and admins). */
export function useDeletedVaults() {
  const { current } = useCurrentWorkspace();
  return useInfiniteQuery({
    queryKey: workspaceScopedKey(current?.id, "vaults", "trash"),
    queryFn: ({ pageParam }) => vaultService.deleted(pageParam, PAGE),
    initialPageParam: 1,
    getNextPageParam: ({ meta }) => nextPage(meta),
    enabled: !!current,
  });
}

export interface Trashed {
  id: string;
  /** Where a secret was; a vault has none. */
  vaultId?: string;
}

/** Restoring or deleting changes the vaults, the secrets in them and the counts. */
export function useTrashActions() {
  const queryClient = useQueryClient();
  const { current } = useCurrentWorkspace();
  const onSettled = () =>
    Promise.all([
      queryClient.invalidateQueries({ queryKey: workspaceScopedKey(current?.id) }),
      queryClient.invalidateQueries({ queryKey: WORKSPACES_QUERY_KEY }),
    ]);
  return {
    restore: useMutation({
      mutationFn: async (items: Trashed[]) => {
        for (const { id, vaultId } of items) if (!vaultId) await vaultService.restore(id);
        const secrets = items.flatMap(({ id, vaultId }) => (vaultId ? [{ id, vaultId }] : []));
        for (const [vaultId, secretIds] of byVault(secrets)) {
          await secretService.bulk(vaultId, { action: "restore", secretIds });
        }
      },
      onSettled,
    }),
    remove: useMutation({
      mutationFn: (items: Trashed[]) =>
        trashService.delete(
          items.flatMap((i) => (i.vaultId ? [i.id] : [])),
          items.flatMap((i) => (i.vaultId ? [] : [i.id])),
        ),
      onSettled,
    }),
  };
}

const DELETED_WORKSPACES_KEY = ["deleted-workspaces"];

/** The caller's own deleted workspaces that can still be restored. */
export function useDeletedWorkspaces() {
  return useQuery({
    queryKey: DELETED_WORKSPACES_KEY,
    queryFn: () => workspaceService.deleted(),
    // Deleting one happens on another page.
    staleTime: 0,
  });
}

export function useRestoreWorkspace() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => workspaceService.restore(id),
    onSuccess: () =>
      Promise.all([
        queryClient.invalidateQueries({ queryKey: DELETED_WORKSPACES_KEY }),
        queryClient.invalidateQueries({ queryKey: WORKSPACES_QUERY_KEY }),
      ]),
  });
}
