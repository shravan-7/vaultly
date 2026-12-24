import { apiClient } from "./api-client";
import type { ApiResponse, PageMeta, WorkspaceRole } from "@/types";

/** What a notification is about, and what an email preference is per. */
export type NotificationKind =
  | "access_requested"
  | "access_decided"
  | "access_expiring"
  | "secret_expiring"
  | "secret_rotation_due"
  | "secret_received"
  | "workspace_invited"
  | "role_changed"
  | "webhook_disabled"
  | "two_factor_reset";

/** What a notification shows and links to; which fields are set depends on its kind. */
export interface NotificationData {
  vaultId?: string;
  vaultName?: string;
  secretId?: string;
  requestId?: string;
  inviteId?: string;
  webhookId?: string;
  webhookName?: string;
  /** Who did it: the requester, the inviter, or whoever changed the role. */
  personName?: string;
  personEmail?: string;
  decision?: "approved" | "rejected";
  reason?: string;
  role?: WorkspaceRole;
  previousRole?: WorkspaceRole;
  expiresAt?: string;
  /** The access has already ended, rather than ending soon. */
  ended?: boolean;
}

/** One of the caller's notifications (Slice 10.1, API ADR-073). */
export interface AppNotification {
  id: string;
  kind: NotificationKind;
  /** Null for one about the account itself. */
  workspace: { id: string; name: string } | null;
  data: NotificationData;
  createdAt: string;
  readAt: string | null;
}

export interface NotificationPage {
  notifications: AppNotification[];
  total: number;
  /** How many are unread in all, not just on this page. */
  unread: number;
}

export interface NotificationPreference {
  kind: NotificationKind;
  email: boolean;
  /** This email can't be turned off. */
  required: boolean;
}

/** The caller's notifications, across every workspace they're in. */
export const notificationService = {
  async list(perPage: number): Promise<NotificationPage> {
    const response = await apiClient.get<
      ApiResponse<AppNotification[]> & { meta: (PageMeta & { unread: number }) | null }
    >("/users/me/notifications", { params: { perPage } });
    return {
      notifications: response.data.data ?? [],
      total: response.data.meta?.total ?? 0,
      unread: response.data.meta?.unread ?? 0,
    };
  },

  async markRead(id: string): Promise<void> {
    await apiClient.post(`/users/me/notifications/${encodeURIComponent(id)}/read`);
  },

  async markAllRead(): Promise<void> {
    await apiClient.post("/users/me/notifications/read-all");
  },

  async preferences(): Promise<NotificationPreference[]> {
    const response = await apiClient.get<ApiResponse<NotificationPreference[]>>(
      "/users/me/notification-preferences",
    );
    return response.data.data ?? [];
  },

  /** Turn one kind's email on or off; resolves to every preference. */
  async setPreference(kind: NotificationKind, email: boolean): Promise<NotificationPreference[]> {
    const response = await apiClient.put<ApiResponse<NotificationPreference[]>>(
      "/users/me/notification-preferences",
      { kind, email },
    );
    return response.data.data ?? [];
  },
};
