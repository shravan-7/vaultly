"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useCurrentWorkspace, workspaceScopedKey } from "@/lib/workspace/hooks";
import { serviceAccountService } from "@/services/service-accounts";
import type { ServiceAccountRole } from "@/types";

/** The workspace's service accounts (owners and admins; Slice 8.1). */
export function useServiceAccounts(enabled = true) {
  const { current } = useCurrentWorkspace();
  return useQuery({
    queryKey: workspaceScopedKey(current?.id, "service-accounts"),
    queryFn: () => serviceAccountService.list(),
    enabled: !!current && enabled,
  });
}

/** One account and its tokens. */
export function useServiceAccount(id: string) {
  const { current } = useCurrentWorkspace();
  return useQuery({
    queryKey: workspaceScopedKey(current?.id, "service-accounts", id),
    queryFn: () => serviceAccountService.get(id),
    enabled: !!current,
  });
}

/** Create, change and delete accounts, and mint and revoke their tokens. */
export function useServiceAccountActions() {
  const { current } = useCurrentWorkspace();
  const queryClient = useQueryClient();
  // The list, each account, and the grant picker's candidates.
  const refresh = () =>
    Promise.all([
      queryClient.invalidateQueries({
        queryKey: workspaceScopedKey(current?.id, "service-accounts"),
      }),
      queryClient.invalidateQueries({
        queryKey: workspaceScopedKey(current?.id, "members", "grantable"),
      }),
    ]);
  return {
    create: useMutation({
      mutationFn: ({ name, role }: { name: string; role: ServiceAccountRole }) =>
        serviceAccountService.create(name, role),
      onSuccess: refresh,
    }),
    update: useMutation({
      mutationFn: ({ id, ...changes }: { id: string; name?: string; role?: ServiceAccountRole }) =>
        serviceAccountService.update(id, changes),
      onSuccess: refresh,
    }),
    remove: useMutation({
      mutationFn: (id: string) => serviceAccountService.remove(id),
      // Its grants went with it.
      onSuccess: () =>
        Promise.all([
          refresh(),
          queryClient.invalidateQueries({ queryKey: workspaceScopedKey(current?.id, "vaults") }),
        ]),
    }),
    createToken: useMutation({
      mutationFn: ({
        id,
        name,
        expiresAt,
      }: {
        id: string;
        name: string;
        expiresAt: string | null;
      }) => serviceAccountService.createToken(id, name, expiresAt),
      onSuccess: refresh,
    }),
    revokeToken: useMutation({
      mutationFn: ({ id, tokenId }: { id: string; tokenId: string }) =>
        serviceAccountService.revokeToken(id, tokenId),
      onSuccess: refresh,
    }),
  };
}
