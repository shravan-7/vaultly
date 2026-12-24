"use client";

import {
  keepPreviousData,
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { useCurrentWorkspace, workspaceScopedKey } from "@/lib/workspace/hooks";
import { useInstance } from "@/lib/instance";
import { everyPage, nextPage } from "@/lib/every-page";
import { shareService, type ShareInput } from "@/services/shares";
import type { ShareStatusFilter } from "@/types";

/**
 * Whether this instance has share links on. True until it's known: the API
 * has the last word.
 */
export function useShareLinksEnabled(): boolean {
  return useInstance().data?.shareLinksEnabled !== false;
}

/** Share links in the current workspace (or for one secret), a page at a time. */
export function useShareLinks(params: {
  secretId?: string;
  status?: ShareStatusFilter;
  search?: string;
}) {
  const { current } = useCurrentWorkspace();
  return useInfiniteQuery({
    queryKey: workspaceScopedKey(current?.id, "share-links", params),
    queryFn: ({ pageParam }) => shareService.list({ ...params, page: pageParam }),
    initialPageParam: 1,
    getNextPageParam: ({ meta }) => nextPage(meta),
    enabled: !!current,
    placeholderData: keepPreviousData,
  });
}

/** Every active link, kept fresh: the dashboard looks for those about to end. */
export function useActiveShareLinks(enabled: boolean) {
  const { current } = useCurrentWorkspace();
  return useQuery({
    queryKey: workspaceScopedKey(current?.id, "share-links", "all-active"),
    queryFn: () =>
      everyPage(async (page) => {
        const { links, meta } = await shareService.list({ status: "active", page });
        return { items: links, meta };
      }),
    enabled: enabled && !!current,
    refetchInterval: 60_000,
  });
}

/** One link with its newest views (the link detail). */
export function useShareLinkDetail(id: string | null) {
  const { current } = useCurrentWorkspace();
  return useQuery({
    queryKey: workspaceScopedKey(current?.id, "share-links", "detail", id),
    queryFn: () => shareService.detail(id as string),
    enabled: !!current && !!id,
  });
}

function useInvalidateShares() {
  const queryClient = useQueryClient();
  const { current } = useCurrentWorkspace();
  return () =>
    queryClient.invalidateQueries({ queryKey: workspaceScopedKey(current?.id, "share-links") });
}

export function useCreateShareLink(vaultId: string, secretId: string) {
  const invalidate = useInvalidateShares();
  return useMutation({
    mutationFn: (input: ShareInput) => shareService.create(vaultId, secretId, input),
    onSuccess: invalidate,
  });
}

export function useRevokeShareLink() {
  const invalidate = useInvalidateShares();
  return useMutation({
    mutationFn: (id: string) => shareService.revoke(id),
    onSuccess: invalidate,
  });
}
