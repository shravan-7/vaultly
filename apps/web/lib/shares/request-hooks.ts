"use client";

import { useInfiniteQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { useCurrentWorkspace, workspaceScopedKey } from "@/lib/workspace/hooks";
import { nextPage } from "@/lib/every-page";
import { secretRequestService, type SecretRequestInput } from "@/services/secret-requests";

/** Under the share links' key: the same live updates touch both. */
const key = (workspaceId: string | undefined) =>
  workspaceScopedKey(workspaceId, "share-links", "requests");

/** The secrets asked for that haven't come yet. */
export function useSecretRequests() {
  const { current } = useCurrentWorkspace();
  return useInfiniteQuery({
    queryKey: key(current?.id),
    queryFn: ({ pageParam }) => secretRequestService.list(pageParam),
    initialPageParam: 1,
    getNextPageParam: ({ meta }) => nextPage(meta),
    enabled: !!current,
  });
}

function useInvalidateRequests() {
  const queryClient = useQueryClient();
  const { current } = useCurrentWorkspace();
  return () => queryClient.invalidateQueries({ queryKey: key(current?.id) });
}

export function useAskForSecret() {
  const invalidate = useInvalidateRequests();
  return useMutation({
    mutationFn: ({ vaultId, input }: { vaultId: string; input: SecretRequestInput }) =>
      secretRequestService.create(vaultId, input),
    onSuccess: invalidate,
  });
}

export function useWithdrawSecretRequest() {
  const invalidate = useInvalidateRequests();
  return useMutation({
    mutationFn: (id: string) => secretRequestService.withdraw(id),
    onSuccess: invalidate,
  });
}
