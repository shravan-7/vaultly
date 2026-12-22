"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useCurrentWorkspace, workspaceScopedKey } from "@/lib/workspace/hooks";
import { instanceService } from "@/services/instance";
import { shareService, type ShareInput } from "@/services/shares";
import type { ShareStatusFilter } from "@/types";

/**
 * Whether this instance has share links on. True until it's known: the API
 * has the last word.
 */
export function useShareLinksEnabled(): boolean {
  const instance = useQuery({
    queryKey: ["instance"],
    queryFn: instanceService.get,
    staleTime: 60_000,
  });
  return instance.data?.shareLinksEnabled !== false;
}

/** Share links in the current workspace (or for one secret). */
export function useShareLinks(
  params: { secretId?: string; status?: ShareStatusFilter },
  refetchInterval?: number,
  enabled = true,
) {
  const { current } = useCurrentWorkspace();
  return useQuery({
    queryKey: workspaceScopedKey(current?.id, "share-links", params),
    queryFn: () => shareService.list(params),
    enabled: enabled && !!current,
    refetchInterval: refetchInterval ?? false,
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
