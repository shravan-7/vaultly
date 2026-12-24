"use client";

import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { everyPage, nextPage } from "@/lib/every-page";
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

async function loadRequests(params: AccessRequestListParams, page: number) {
  const { data, meta } = await accessRequestService.list({
    perPage: PAGE_SIZE,
    ...params,
    page,
  });
  const items = data ?? [];
  return { items, meta: meta ?? { page, perPage: PAGE_SIZE, total: items.length } };
}

export function useAccessRequests(params: AccessRequestListParams, enabled = true) {
  const { current } = useCurrentWorkspace();
  return useInfiniteQuery({
    queryKey: workspaceScopedKey(current?.id, "access-requests", "list", params),
    queryFn: ({ pageParam }) => loadRequests(params, pageParam),
    initialPageParam: 1,
    getNextPageParam: ({ meta }) => nextPage(meta),
    enabled: !!current?.id && enabled,
    // A request made between pages can repeat one across them.
    select: ({ pages }) => [
      ...new Map(pages.flatMap((p) => p.items).map((r) => [r.id, r])).values(),
    ],
  });
}

/** Everything the caller asked for: a vault's page looks for its own there. */
export function useAllMyRequests() {
  const { current } = useCurrentWorkspace();
  return useQuery({
    queryKey: workspaceScopedKey(current?.id, "access-requests", "all-mine"),
    queryFn: () => everyPage((page) => loadRequests({ mine: true }, page)),
    enabled: !!current?.id,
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
      queryClient.invalidateQueries({ queryKey: workspaceScopedKey(current?.id, "dashboard") }),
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
