"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { SecretFilters } from "@/lib/secrets/filters";
import { useCurrentWorkspace, workspaceScopedKey } from "@/lib/workspace/hooks";
import { savedFilterService } from "@/services/saved-filters";

/** The caller's saved filters for a vault (null: workspace search). */
export function useSavedFilters(vaultId: string | null) {
  const { current } = useCurrentWorkspace();
  return useQuery({
    queryKey: workspaceScopedKey(current?.id, "saved-filters", vaultId ?? "workspace"),
    queryFn: () => savedFilterService.list(vaultId),
    enabled: !!current,
  });
}

function useInvalidateSavedFilters() {
  const queryClient = useQueryClient();
  const { current } = useCurrentWorkspace();
  return () =>
    queryClient.invalidateQueries({ queryKey: workspaceScopedKey(current?.id, "saved-filters") });
}

export function useSaveFilter(vaultId: string | null) {
  const invalidate = useInvalidateSavedFilters();
  return useMutation({
    mutationFn: ({ name, filters }: { name: string; filters: SecretFilters }) =>
      savedFilterService.create(vaultId, name, filters),
    onSuccess: invalidate,
  });
}

export function useRenameSavedFilter() {
  const invalidate = useInvalidateSavedFilters();
  return useMutation({
    mutationFn: ({ id, name }: { id: string; name: string }) => savedFilterService.rename(id, name),
    onSuccess: invalidate,
  });
}

export function useDeleteSavedFilter() {
  const invalidate = useInvalidateSavedFilters();
  return useMutation({
    mutationFn: (id: string) => savedFilterService.remove(id),
    onSuccess: invalidate,
  });
}
