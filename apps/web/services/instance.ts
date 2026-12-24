import { apiClient } from "./api-client";
import type { ApiResponse } from "@/types";

/** Who may create an account on this instance (ADR-056). */
export type SignupMode = "open" | "invite" | "closed";

/** GET /instance: what the sign-up page needs before anyone types. */
export interface InstanceInfo {
  signupMode: SignupMode;
  /** No account yet: the next registration sets the instance up. */
  setupRequired: boolean;
  /** Only some email domains may sign up (the list isn't disclosed). */
  signupDomainsRestricted: boolean;
  /** Secrets can be shared by link (SHARE_LINKS_ENABLED). */
  shareLinksEnabled: boolean;
  /** Days a deleted secret, vault or workspace can be restored (TRASH_RETENTION_DAYS). */
  trashRetentionDays: number;
  /** Sign out after this long without activity; 0 is never (IDLE_SIGN_OUT_MINUTES). */
  idleSignOutMinutes: number;
}

export const instanceService = {
  async get(): Promise<InstanceInfo> {
    const response = await apiClient.get<ApiResponse<InstanceInfo>>("/instance");
    if (!response.data.data) throw new Error("The instance settings are missing.");
    return response.data.data;
  },
};

/** Whether the sign-up form should show at all. */
export function signupOpenFor(info: InstanceInfo | undefined): boolean {
  return !info || info.setupRequired || info.signupMode !== "closed";
}
