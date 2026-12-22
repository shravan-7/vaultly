"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useCurrentWorkspace, workspaceScopedKey } from "@/lib/workspace/hooks";
import { can } from "@/lib/workspace/permissions";
import { serviceAccountService } from "@/services/service-accounts";
import { workspaceService } from "@/services/workspaces";
import type { ServiceAccountRole, WorkspaceRole } from "@/types";

/** Someone a vault can be granted to: a member, a viewer or a service account. */
export interface Grantee {
  userId: string;
  fullName: string;
  /** Their address, or "service account". */
  email: string;
  role: WorkspaceRole;
  serviceAccount: boolean;
}

/** One cache entry for every grantee picker, so they share a shape. */
export const granteesKey = (workspaceId: string | undefined) =>
  workspaceScopedKey(workspaceId, "members", "grantees");

/**
 * Members and viewers, then the service accounts (Slice 8.1): who a vault
 * can be granted to. Owners and admins open every vault already. Service
 * accounts are listed only to roles that may see them.
 */
export function useGrantees(enabled = true) {
  const { current } = useCurrentWorkspace();
  const workspaceId = current?.id;
  const withServiceAccounts = can(current?.role, "manage_members");
  return useQuery({
    queryKey: [...granteesKey(workspaceId), withServiceAccounts],
    queryFn: async (): Promise<Grantee[]> => {
      const [page, accounts] = await Promise.all([
        workspaceService.members(workspaceId as string, 100),
        withServiceAccounts ? serviceAccountService.list() : Promise.resolve([]),
      ]);
      const people = page.members
        .filter((m) => m.role === "member" || m.role === "viewer")
        .map((m) => ({
          userId: m.userId,
          fullName: m.fullName,
          email: m.email,
          role: m.role,
          serviceAccount: false,
        }));
      const services = accounts.map((sa) => ({
        userId: sa.id,
        fullName: sa.name,
        email: "service account",
        role: sa.role,
        serviceAccount: true,
      }));
      return [...people, ...services];
    },
    enabled: !!workspaceId && enabled,
  });
}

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
        queryKey: granteesKey(current?.id),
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
      gcTime: 0, // the token is shown once
      onSuccess: refresh,
    }),
    revokeToken: useMutation({
      mutationFn: ({ id, tokenId }: { id: string; tokenId: string }) =>
        serviceAccountService.revokeToken(id, tokenId),
      onSuccess: refresh,
    }),
  };
}
