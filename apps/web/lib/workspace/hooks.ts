"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useSession } from "@/lib/auth";
import { everyPage } from "@/lib/every-page";
import { workspaceService, type CreateWorkspaceInput } from "@/services/workspaces";
import type { InviteInput, ApiResponse, IPAllowlist, Workspace, WorkspaceRole } from "@/types";
import {
  WORKSPACES_QUERY_KEY,
  forgetWorkspace,
  markGoing,
  noticeLost,
  pickWorkspace,
  workspaceScopedKey,
} from "./resolve";
import { useWorkspaceStore } from "./store";

/**
 * Workspace data hooks. The list lives under WORKSPACES_QUERY_KEY so the
 * X-Workspace-ID interceptor can resolve the effective workspace from the
 * cache synchronously (resolve.ts).
 */

/** Loads the caller's workspaces, and says which they've lost since the last time. */
export async function loadWorkspaces() {
  const response = await workspaceService.list();
  if (response.data) noticeLost(response.data);
  return response;
}

/** The caller's workspaces. */
export function useWorkspaces() {
  const { isAuthenticated } = useSession();
  return useQuery({
    queryKey: WORKSPACES_QUERY_KEY,
    queryFn: loadWorkspaces,
    enabled: isAuthenticated,
    select: (response) => response.data ?? [],
  });
}

/**
 * The effective workspace: the explicit choice if it still exists, else the
 * first one (`pickWorkspace`). `null` once loaded means the user has no workspaces.
 */
export function useCurrentWorkspace() {
  const query = useWorkspaces();
  const workspaceId = useWorkspaceStore((state) => state.workspaceId);
  const linkedId = useWorkspaceStore((state) => state.linkedId);
  const list = query.data ?? [];
  const current = pickWorkspace(list, { linkedId, workspaceId });
  return { ...query, workspaces: list, current };
}

export { workspaceScopedKey };

/** Everyone in a workspace, or everyone with one role, however many. */
export const everyMember = (workspaceId: string, role?: WorkspaceRole) =>
  everyPage(async (page) => {
    const { members, meta } = await workspaceService.members(workspaceId, page, role);
    return { items: members, meta };
  });

/** The workspace's live members, owner first (Slice 2.3). */
export function useMembers(workspaceId: string | null | undefined) {
  return useQuery({
    queryKey: workspaceScopedKey(workspaceId, "members"),
    queryFn: () => everyMember(workspaceId as string),
    enabled: !!workspaceId,
  });
}

/** Where the workspace may be used from (owner and admins; Slice 12.3). */
export function useIPAllowlist(workspaceId: string) {
  return useQuery({
    queryKey: workspaceScopedKey(workspaceId, "ip-allowlist"),
    queryFn: () => workspaceService.ipAllowlist(workspaceId),
  });
}

export function useSetIPAllowlist(workspaceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (list: Omit<IPAllowlist, "yourIp">) =>
      workspaceService.setIPAllowlist(workspaceId, list),
    onSuccess: (saved) =>
      queryClient.setQueryData(workspaceScopedKey(workspaceId, "ip-allowlist"), saved),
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
      mutationFn: (input: InviteInput) => workspaceService.invite(workspaceId, input),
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

/** Change a member's role or remove them; each refreshes the members. */
export function useMemberActions(workspaceId: string) {
  const queryClient = useQueryClient();
  const refresh = () =>
    queryClient.invalidateQueries({ queryKey: workspaceScopedKey(workspaceId, "members") });
  return {
    changeRole: useMutation({
      mutationFn: ({ userId, role }: { userId: string; role: WorkspaceRole }) =>
        workspaceService.changeMemberRole(workspaceId, userId, role),
      onSuccess: refresh,
    }),
    remove: useMutation({
      mutationFn: (userId: string) => workspaceService.removeMember(workspaceId, userId),
      // Their links were revoked too.
      onSuccess: () =>
        Promise.all([
          refresh(),
          queryClient.invalidateQueries({
            queryKey: workspaceScopedKey(workspaceId, "share-links"),
          }),
        ]),
    }),
  };
}

/**
 * Leave a workspace. The caller navigates away first, then calls `forget`
 * to drop it from the list and cache quietly, so the page they were on
 * never re-renders with another workspace's data.
 */
export function useLeaveWorkspace() {
  const mutation = useMutation({
    mutationFn: (id: string) => workspaceService.leave(id),
    onMutate: (id) => markGoing(id, true),
    onError: (_error, id) => markGoing(id, false),
  });
  const forget = (id: string) => {
    forgetWorkspace(id, { notify: false });
    markGoing(id, false);
  };
  return { ...mutation, forget };
}

/** The workspace's admins: who ownership can go to (Slice 2.7). */
export function useAdmins(workspaceId: string | null | undefined, enabled: boolean) {
  return useQuery({
    queryKey: workspaceScopedKey(workspaceId, "members", "admins"),
    queryFn: () => everyMember(workspaceId as string, "admin"),
    enabled: !!workspaceId && enabled,
  });
}

/**
 * Transfer ownership. The caller's role in the cached list becomes admin at
 * once, so the page re-renders as an admin before the refetch lands.
 */
export function useTransferOwnership(workspaceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ userId, password }: { userId: string; password: string }) =>
      workspaceService.transfer(workspaceId, userId, password),
    onSuccess: async (updated) => {
      queryClient.setQueryData<ApiResponse<Workspace[]>>(WORKSPACES_QUERY_KEY, (list) =>
        list?.data
          ? {
              ...list,
              data: list.data.map((ws) =>
                ws.id === workspaceId
                  ? { ...ws, role: updated.role, ownerId: updated.ownerId }
                  : ws,
              ),
            }
          : list,
      );
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: WORKSPACES_QUERY_KEY }),
        queryClient.invalidateQueries({ queryKey: workspaceScopedKey(workspaceId, "members") }),
      ]);
    },
  });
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
    onMutate: (id) => markGoing(id, true),
    onSettled: (_data, _error, id) => markGoing(id, false),
    onSuccess: async (_data, id) => {
      const store = useWorkspaceStore.getState();
      if (store.workspaceId === id) store.clearWorkspace();
      queryClient.removeQueries({ queryKey: workspaceScopedKey(id) });
      await queryClient.invalidateQueries({ queryKey: WORKSPACES_QUERY_KEY });
    },
  });
}
