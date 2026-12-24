"use client";

import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { nextPage } from "@/lib/every-page";
import { useCurrentWorkspace, workspaceScopedKey } from "@/lib/workspace/hooks";
import { auditService, type AuditFilters } from "@/services/audit";

/** The audit log, newest first, one cursor page at a time. */
export function useAuditLog(filters: AuditFilters) {
  const { current } = useCurrentWorkspace();
  return useInfiniteQuery({
    queryKey: workspaceScopedKey(current?.id, "audit", filters),
    queryFn: ({ pageParam }) => auditService.list(filters, pageParam),
    initialPageParam: "",
    getNextPageParam: (last) => (last.meta.hasMore ? last.meta.nextCursor : undefined),
    enabled: !!current,
  });
}

export function useAuditActors() {
  const { current } = useCurrentWorkspace();
  return useQuery({
    queryKey: workspaceScopedKey(current?.id, "audit-actors"),
    queryFn: () => auditService.actors(),
    enabled: !!current,
  });
}

/** The secrets whose values someone has had, a page at a time. */
export function useKnownSecrets(personId: string) {
  const { current } = useCurrentWorkspace();
  return useInfiniteQuery({
    queryKey: workspaceScopedKey(current?.id, "audit-known", personId),
    queryFn: ({ pageParam }) => auditService.knownSecrets(personId, pageParam),
    initialPageParam: 1,
    getNextPageParam: (last) => nextPage(last.meta),
    enabled: !!current,
    // Changed on other pages, by other people: look again each visit.
    refetchOnMount: "always",
  });
}

/** Take a secret off someone's list; refreshes the list. */
export function useMarkKnownSecretDone(personId: string) {
  const { current } = useCurrentWorkspace();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (secretId: string) => auditService.markKnownSecretDone(personId, secretId),
    onSuccess: () =>
      queryClient.invalidateQueries({
        queryKey: workspaceScopedKey(current?.id, "audit-known", personId),
      }),
  });
}
