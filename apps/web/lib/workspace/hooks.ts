"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useSession } from "@/lib/auth";
import { workspaceService, type CreateWorkspaceInput } from "@/services/workspaces";
import type { Workspace, WorkspaceRole } from "@/types";
import { WORKSPACES_QUERY_KEY } from "./resolve";
import { useWorkspaceStore } from "./store";

/**
 * Workspace data hooks. The list lives under WORKSPACES_QUERY_KEY so the
 * X-Workspace-ID interceptor can resolve the effective workspace from the
 * cache synchronously (resolve.ts).
 */

/** The caller's workspaces. */
export function useWorkspaces() {
  const { isAuthenticated } = useSession();
  return useQuery({
    queryKey: WORKSPACES_QUERY_KEY,
    queryFn: () => workspaceService.list(),
    enabled: isAuthenticated,
    select: (response) => response.data ?? [],
  });
}

/**
 * The effective workspace: the explicit choice if it still exists, else the
 * first one. `null` once loaded means the user has no workspaces.
 */
export function useCurrentWorkspace() {
  const query = useWorkspaces();
  const chosenId = useWorkspaceStore((state) => state.workspaceId);
  const list = query.data ?? [];
  const current = list.find((ws) => ws.id === chosenId) ?? list[0] ?? null;
  return { ...query, workspaces: list, current };
}

/**
 * Query keys for data inside a workspace start with this prefix, so switching
 * or deleting a workspace never serves another workspace's cached rows.
 */
export const workspaceScopedKey = (workspaceId: string | null | undefined, ...parts: unknown[]) =>
  ["ws", workspaceId ?? "none", ...parts] as const;

/** The workspace's live members, owner first (Slice 2.3). */
export function useMembers(workspaceId: string | null | undefined) {
  return useQuery({
    queryKey: workspaceScopedKey(workspaceId, "members"),
    queryFn: () => workspaceService.members(workspaceId as string),
    enabled: !!workspaceId,
  });
}

/** The workspace's open invitations (owner and admins; Slice 2.5). */
export function useInvites(workspaceId: string | null | undefined, enabled: boolean) {
  return useQuery({
    queryKey: workspaceScopedKey(workspaceId, "invites"),
    queryFn: () => workspaceService.invites(workspaceId as string),
    enabled: !!workspaceId && enabled,
  });
}

/** Invite, resend and cancel; each refreshes the open invites. */
export function useInviteActions(workspaceId: string) {
  const queryClient = useQueryClient();
  const refresh = () =>
    queryClient.invalidateQueries({ queryKey: workspaceScopedKey(workspaceId, "invites") });
  return {
    invite: useMutation({
      mutationFn: ({ email, role }: { email: string; role: WorkspaceRole }) =>
        workspaceService.invite(workspaceId, email, role),
      onSuccess: refresh,
    }),
    resend: useMutation({
      mutationFn: (inviteId: string) => workspaceService.resendInvite(workspaceId, inviteId),
      onSuccess: refresh,
    }),
    cancel: useMutation({
      mutationFn: (inviteId: string) => workspaceService.cancelInvite(workspaceId, inviteId),
      onSuccess: refresh,
    }),
  };
}

export function useCreateWorkspace() {
  const queryClient = useQueryClient();
  const setWorkspace = useWorkspaceStore((state) => state.setWorkspace);
  return useMutation({
    mutationFn: (input: CreateWorkspaceInput) => workspaceService.create(input),
    onSuccess: async (created: Workspace) => {
      setWorkspace(created.id);
      await queryClient.invalidateQueries({ queryKey: WORKSPACES_QUERY_KEY });
    },
  });
}

export function useRenameWorkspace() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ id, name }: { id: string; name: string }) => workspaceService.rename(id, name),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: WORKSPACES_QUERY_KEY }),
  });
}

export function useDeleteWorkspace() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => workspaceService.remove(id),
    onSuccess: async (_data, id) => {
      const store = useWorkspaceStore.getState();
      if (store.workspaceId === id) store.clearWorkspace();
      queryClient.removeQueries({ queryKey: workspaceScopedKey(id) });
      await queryClient.invalidateQueries({ queryKey: WORKSPACES_QUERY_KEY });
    },
  });
}
