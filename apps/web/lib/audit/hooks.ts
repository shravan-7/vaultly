"use client";

import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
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
