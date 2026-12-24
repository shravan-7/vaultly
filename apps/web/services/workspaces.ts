import { apiClient } from "./api-client";
import { reverifyWith } from "@/lib/auth/reverify";
import type {
  ApiResponse,
  IPAllowlist,
  Invite,
  InviteView,
  Member,
  MemberRoleChanged,
  PageMeta,
  Workspace,
  WorkspaceRole,
} from "@/types";

/** Which invite: by its link's token, or by id from a notification (Slice 10.1). */
export type InviteRef = { token: string } | { inviteId: string };

export interface CreateWorkspaceInput {
  name: string;
  /** Optional; the API derives one from the name when omitted. */
  slug?: string;
}

/**
 * Workspace endpoints. These manage workspaces (the id is in the path), so
 * they are workspace-agnostic; the X-Workspace-ID header for workspace-scoped
 * endpoints elsewhere is attached by the workspace interceptor.
 */
export const workspaceService = {
  /** Every workspace the signed-in user is a member of, with their role. */
  async list(): Promise<ApiResponse<Workspace[]>> {
    const response = await apiClient.get<ApiResponse<Workspace[]>>("/workspaces");
    return response.data;
  },

  async get(id: string): Promise<Workspace> {
    const response = await apiClient.get<ApiResponse<Workspace>>(`/workspaces/${id}`);
    return response.data.data as Workspace;
  },

  async create(input: CreateWorkspaceInput): Promise<Workspace> {
    const response = await apiClient.post<ApiResponse<Workspace>>("/workspaces", input);
    return response.data.data as Workspace;
  },

  async rename(id: string, name: string): Promise<Workspace> {
    const response = await apiClient.patch<ApiResponse<Workspace>>(`/workspaces/${id}`, { name });
    return response.data.data as Workspace;
  },

  async remove(id: string): Promise<void> {
    await apiClient.delete(`/workspaces/${id}`);
  },

  /** Your own deleted workspaces that can still be restored. */
  async deleted(): Promise<Workspace[]> {
    const response = await apiClient.get<ApiResponse<Workspace[]>>("/workspaces/deleted");
    return response.data.data ?? [];
  },

  async restore(id: string): Promise<Workspace> {
    const response = await apiClient.post<ApiResponse<Workspace>>(`/workspaces/${id}/restore`);
    return response.data.data as Workspace;
  },

  /** Where it may be used from (owner and admins; Slice 12.3). */
  async ipAllowlist(id: string): Promise<IPAllowlist> {
    const response = await apiClient.get<ApiResponse<IPAllowlist>>(
      `/workspaces/${id}/ip-allowlist`,
    );
    return response.data.data as IPAllowlist;
  },

  /** Replace both lists (owner). */
  async setIPAllowlist(id: string, list: Omit<IPAllowlist, "yourIp">): Promise<IPAllowlist> {
    const response = await apiClient.put<ApiResponse<IPAllowlist>>(
      `/workspaces/${id}/ip-allowlist`,
      list,
    );
    return response.data.data as IPAllowlist;
  },

  /** The workspace's open invitations, newest first (owner and admins). */
  async invites(id: string): Promise<Invite[]> {
    const response = await apiClient.get<ApiResponse<Invite[]>>(`/workspaces/${id}/invites`);
    return response.data.data ?? [];
  },

  /** Invite an address with a role; the API emails the link. */
  async invite(id: string, email: string, role: WorkspaceRole): Promise<Invite> {
    const response = await apiClient.post<ApiResponse<Invite>>(`/workspaces/${id}/invites`, {
      email,
      role,
    });
    return response.data.data as Invite;
  },

  /** Email a fresh link; the old one stops working. */
  async resendInvite(id: string, inviteId: string): Promise<Invite> {
    const response = await apiClient.post<ApiResponse<Invite>>(
      `/workspaces/${id}/invites/${inviteId}/resend`,
      {},
    );
    return response.data.data as Invite;
  },

  async cancelInvite(id: string, inviteId: string): Promise<void> {
    await apiClient.delete(`/workspaces/${id}/invites/${inviteId}`);
  },

  /** What an invite offers the signed-in user. The token goes in the body. */
  async inspectInvite(invite: InviteRef): Promise<InviteView> {
    const response = await apiClient.post<ApiResponse<InviteView>>("/invites/inspect", invite);
    return response.data.data as InviteView;
  },

  /** Join the workspace an invite is for. */
  async acceptInvite(invite: InviteRef): Promise<{ workspaceId: string; role: WorkspaceRole }> {
    const response = await apiClient.post<
      ApiResponse<{ workspaceId: string; role: WorkspaceRole }>
    >("/invites/accept", invite);
    return response.data.data as { workspaceId: string; role: WorkspaceRole };
  },

  /** Change a member's role (Slice 2.6). Owner is never a target role. */
  async changeMemberRole(
    id: string,
    userId: string,
    role: WorkspaceRole,
  ): Promise<MemberRoleChanged> {
    const response = await apiClient.patch<ApiResponse<MemberRoleChanged>>(
      `/workspaces/${id}/members/${userId}/role`,
      { role },
    );
    return response.data.data as MemberRoleChanged;
  },

  /** Remove someone; their share links in the workspace are revoked. */
  async removeMember(id: string, userId: string): Promise<void> {
    await apiClient.delete(`/workspaces/${id}/members/${userId}`);
  },

  /** Leave the workspace (anyone but the owner). */
  async leave(id: string): Promise<void> {
    await apiClient.post(`/workspaces/${id}/leave`, {});
  },

  /**
   * Hand the workspace to one of its admins (Slice 2.7). Needs the owner's
   * password; returns the workspace as the caller now sees it (as admin).
   */
  async transfer(id: string, userId: string, password: string): Promise<Workspace> {
    // It needs recent re-verification too (Slice 4.4): the password already
    // typed does that, so there's no second prompt.
    const response = await apiClient.post<ApiResponse<Workspace>>(
      `/workspaces/${id}/transfer`,
      { userId, password },
      reverifyWith(password),
    );
    return response.data.data as Workspace;
  },

  /** A page of the workspace's live members, owner first; optionally one role. */
  async members(
    id: string,
    perPage = 100,
    role?: WorkspaceRole,
  ): Promise<{ members: Member[]; meta: PageMeta }> {
    const response = await apiClient.get<ApiResponse<Member[]> & { meta: PageMeta }>(
      `/workspaces/${id}/members`,
      { params: role ? { perPage, role } : { perPage } },
    );
    return { members: response.data.data ?? [], meta: response.data.meta };
  },
};
