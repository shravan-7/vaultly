import { apiClient } from "./api-client";
import type { ApiResponse } from "@/types";

/**
 * The admin area (Slice 9.3, API ADR-071): an instance admin manages
 * accounts. Changing one needs a recent re-verification; the shared dialog
 * asks when the API says so (lib/auth/reverify). Nothing here touches a
 * workspace's secrets.
 */

export interface AdminUser {
  id: string;
  email: string;
  fullName: string;
  createdAt: string;
  emailVerified: boolean;
  /** "password", "google", "github". */
  signInMethods: string[];
  totpEnabled: boolean;
  emailOtpEnabled: boolean;
  passkeysEnabled: boolean;
  isInstanceAdmin: boolean;
  disabledAt: string | null;
  lastSeenAt: string | null;
  workspaces: string[];
  /** The addresses of those they own. */
  ownedWorkspaces: string[];
}

export interface AdminUserList {
  users: AdminUser[];
  total: number;
  page: number;
  pageSize: number;
}

export interface TwoFactorResetResult {
  authenticator: boolean;
  emailCodes: boolean;
  passkeys: boolean;
  backupCodes: number;
  emailed: boolean;
}

export interface InstanceAuditEntry {
  id: string;
  actor: string;
  actorId: string | null;
  action: string;
  targetUserId: string | null;
  targetEmail: string;
  metadata: Record<string, unknown>;
  createdAt: string;
}

export interface InstanceAuditPage {
  entries: InstanceAuditEntry[];
  nextCursor: string | null;
}

export interface JobHealth {
  workers: { startedAt: string; status: string; concurrency: number; busy: number }[];
  queues: {
    name: string;
    pending: number;
    active: number;
    scheduled: number;
    retry: number;
    archived: number;
    processedToday: number;
    failedToday: number;
    latencySeconds: number;
    paused: boolean;
  }[];
  schedules: { task: string; spec: string; nextAt: string; prevAt: string | null }[];
  error?: string;
}

export interface InstanceSettings {
  version: string;
  webUrl: string;
  signupMode: "open" | "invite" | "closed";
  signupDomains: string[];
  signInProviders: string[];
  shareLinksEnabled: boolean;
  mail: { driver: string; fromAddress: string; fromName: string; smtpServer?: string };
  exportStorage: string;
  exportBucket?: string;
  trashRetentionDays: number;
  /** 0: kept forever (Slice 10.4). */
  auditRetentionDays: number;
  auditStream: "off" | "http" | "syslog";
  masterKeyId: number;
  /** The OpenID Connect provider, when there is one (Slice 9.4). */
  oidc?: {
    issuer: string;
    clientId: string;
    displayName: string;
    trustEmail: boolean;
    ssoRequired: boolean;
  };
  jobs: JobHealth;
}

const user = (id: string) => `/admin/users/${encodeURIComponent(id)}`;

export const adminService = {
  /** `ssoUnlinked` keeps those who must still link single sign-on. */
  async listUsers(q: string, page: number, ssoUnlinked = false): Promise<AdminUserList> {
    const res = await apiClient.get<ApiResponse<AdminUserList>>("/admin/users", {
      params: { q: q || undefined, page, sso: ssoUnlinked ? "unlinked" : undefined },
    });
    return res.data.data as AdminUserList;
  },
  async setDisabled(id: string, disabled: boolean): Promise<void> {
    await apiClient.post(`${user(id)}/${disabled ? "disable" : "enable"}`);
  },
  async setAdmin(id: string, admin: boolean): Promise<void> {
    if (admin) await apiClient.put(`${user(id)}/admin`);
    else await apiClient.delete(`${user(id)}/admin`);
  },
  async resetTwoFactor(id: string): Promise<TwoFactorResetResult> {
    const res = await apiClient.post<ApiResponse<TwoFactorResetResult>>(
      `${user(id)}/two-factor-reset`,
    );
    return res.data.data as TwoFactorResetResult;
  },
  async resendVerification(id: string): Promise<void> {
    await apiClient.post(`${user(id)}/verification`);
  },
  async settings(): Promise<InstanceSettings> {
    const res = await apiClient.get<ApiResponse<InstanceSettings>>("/admin/settings");
    return res.data.data as InstanceSettings;
  },
  async audit(cursor?: string): Promise<InstanceAuditPage> {
    const res = await apiClient.get<ApiResponse<InstanceAuditPage>>("/admin/audit", {
      params: { cursor },
    });
    return res.data.data as InstanceAuditPage;
  },
};
