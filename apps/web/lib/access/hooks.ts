"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { NOTIFICATIONS_KEY } from "@/lib/notifications/hooks";
import { WORKSPACES_QUERY_KEY } from "@/lib/workspace/resolve";
import { useCurrentWorkspace, workspaceScopedKey } from "@/lib/workspace/hooks";
import { accessRequestService, type AccessRequestListParams } from "@/services/access-requests";

/**
 * Access request hooks (Slice 3.2). Keys live under ["ws", id,
 * "access-requests", …], the prefix the sidebar badge's count uses too, so
 * every change refreshes the badge.
 */

const PAGE_SIZE = 100;

export function useAccessRequests(params: AccessRequestListParams, enabled = true) {
  const { current } = useCurrentWorkspace();
  return useQuery({
    queryKey: workspaceScopedKey(current?.id, "access-requests", "list", params),
    queryFn: () => accessRequestService.list({ perPage: PAGE_SIZE, ...params }),
    enabled: !!current?.id && enabled,
    select: (response) => response.data ?? [],
  });
}

/**
 * Refresh requests, and what a decision changes: vaults (access), the
 * workspace list (its counts) and the bell (nothing left to review).
 */
function useInvalidateRequests() {
  const queryClient = useQueryClient();
  const { current } = useCurrentWorkspace();
  return async () => {
    await Promise.all([
      queryClient.invalidateQueries({
        queryKey: workspaceScopedKey(current?.id, "access-requests"),
      }),
      queryClient.invalidateQueries({ queryKey: workspaceScopedKey(current?.id, "vaults") }),
      queryClient.invalidateQueries({ queryKey: WORKSPACES_QUERY_KEY }),
      queryClient.invalidateQueries({ queryKey: NOTIFICATIONS_KEY }),
    ]);
  };
}

export function useRequestAccess() {
  const invalidate = useInvalidateRequests();
  return useMutation({
    mutationFn: ({ vaultId, message }: { vaultId: string; message: string }) =>
      accessRequestService.create(vaultId, message),
    onSuccess: invalidate,
  });
}

export function useApproveRequest() {
  const invalidate = useInvalidateRequests();
  return useMutation({
    mutationFn: ({ id, expiresAt }: { id: string; expiresAt: string | null }) =>
      accessRequestService.approve(id, expiresAt),
    onSettled: invalidate,
  });
}

export function useRejectRequest() {
  const invalidate = useInvalidateRequests();
  return useMutation({
    mutationFn: ({ id, reason }: { id: string; reason: string }) =>
      accessRequestService.reject(id, reason),
    onSettled: invalidate,
  });
}

export function useWithdrawRequest() {
  const invalidate = useInvalidateRequests();
  return useMutation({
    mutationFn: (id: string) => accessRequestService.withdraw(id),
    onSettled: invalidate,
  });
}
