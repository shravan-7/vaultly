"use client";

import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { NO_FILTERS } from "@/lib/secrets/filters";
import { WORKSPACES_QUERY_KEY } from "@/lib/workspace/resolve";
import { useCurrentWorkspace, workspaceScopedKey } from "@/lib/workspace/hooks";
import { secretService } from "@/services/secrets";
import { vaultService } from "@/services/vaults";
import { workspaceService } from "@/services/workspaces";

const PAGE = 50;

/** Trashed secrets across the vaults the caller can open. */
export function useTrashedSecrets() {
  const { current } = useCurrentWorkspace();
  return useInfiniteQuery({
    queryKey: workspaceScopedKey(current?.id, "secrets", "trash"),
    queryFn: ({ pageParam }) =>
      secretService.search({ ...NO_FILTERS, statuses: ["trashed"] }, pageParam, PAGE),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.nextCursor ?? undefined,
    enabled: !!current,
  });
}

/** Deleted vaults, last deleted first (owner and admins). */
export function useDeletedVaults() {
  const { current } = useCurrentWorkspace();
  return useInfiniteQuery({
    queryKey: workspaceScopedKey(current?.id, "vaults", "trash"),
    queryFn: ({ pageParam }) => vaultService.deleted(pageParam, PAGE),
    initialPageParam: 1,
    getNextPageParam: ({ meta }) =>
      meta.page * meta.perPage < meta.total ? meta.page + 1 : undefined,
    enabled: !!current,
  });
}

/** Restoring either changes the vaults, the secrets in them and the counts. */
export function useRestoreFromTrash() {
  const queryClient = useQueryClient();
  const { current } = useCurrentWorkspace();
  const onSuccess = () =>
    Promise.all([
      queryClient.invalidateQueries({ queryKey: workspaceScopedKey(current?.id) }),
      queryClient.invalidateQueries({ queryKey: WORKSPACES_QUERY_KEY }),
    ]);
  return {
    vault: useMutation({ mutationFn: (id: string) => vaultService.restore(id), onSuccess }),
    secret: useMutation({
      mutationFn: ({ vaultId, id }: { vaultId: string; id: string }) =>
        secretService.restore(vaultId, id),
      onSuccess,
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
