import { isAxiosError } from "axios";
import { apiClient } from "./api-client";
import { ResendCooldownError } from "./auth";
import { swapSession } from "@/lib/auth/swap";
import type { ApiResponse, LoginResponse, User } from "@/types";

/** One live session (Slice 7.3): a sign-in, however often it refreshed. */
export interface ActiveSession {
  id: string;
  /** "Firefox on Linux", from the user agent. */
  browser: string;
  userAgent: string;
  ipAddress: string;
  startedAt: string;
  lastUsedAt: string;
  /** The session this browser is using. */
  current: boolean;
}

/**
 * Account self-service (Slice 7.2, API ADR-062). Changing the password,
 * the email, or deleting the account needs a recent re-verification; the
 * shared dialog asks for it when the API says so (lib/auth/reverify).
 */
export const accountService = {
  /** Set the display name. */
  async updateName(fullName: string): Promise<User> {
    const response = await apiClient.patch<ApiResponse<User>>("/users/me", { fullName });
    return response.data.data as User;
  },

  /**
   * Set a new password. Every session ends, this one included; the API
   * hands back a fresh one, adopted before anything waiting resumes.
   */
  async changePassword(newPassword: string): Promise<void> {
    await swapSession(async (config) => {
      const response = await apiClient.post<ApiResponse<LoginResponse["data"]>>(
        "/users/me/password",
        { newPassword },
        config,
      );
      return { session: response.data.data as LoginResponse["data"] };
    });
  },

  /**
   * Email a confirmation link to a new address. Throws
   * {@link ResendCooldownError} within a minute of the last one (API 429).
   */
  async requestEmailChange(email: string): Promise<void> {
    try {
      await apiClient.post("/users/me/email", { email });
    } catch (err) {
      if (isAxiosError(err) && err.response?.status === 429) {
        const seconds = Number(err.response.headers["retry-after"]);
        throw new ResendCooldownError(Number.isFinite(seconds) && seconds > 0 ? seconds : 60);
      }
      throw err;
    }
  },

  /** Spend the link sent to the new address. Works signed in or out. */
  async confirmEmailChange(token: string): Promise<string> {
    const response = await apiClient.post<ApiResponse<{ email: string }>>(
      "/auth/email-change/confirm",
      { token },
    );
    return (response.data.data as { email: string }).email;
  },

  /** The account's live sessions, newest use first (Slice 7.3). */
  async listSessions(): Promise<ActiveSession[]> {
    const response = await apiClient.get<ApiResponse<ActiveSession[]>>("/users/me/sessions");
    return (response.data.data as ActiveSession[]) ?? [];
  },

  /** Sign one session out: its tokens stop working at once. */
  async signOutSession(id: string): Promise<void> {
    await apiClient.delete(`/users/me/sessions/${encodeURIComponent(id)}`);
  },

  /** Sign out every session but this one; resolves to how many ended. */
  async signOutOthers(): Promise<number> {
    const response = await apiClient.post<ApiResponse<{ signedOut: number }>>(
      "/users/me/sessions/sign-out-others",
    );
    return (response.data.data as { signedOut: number }).signedOut;
  },

  /** Turn the new-browser email on or off. */
  async setNotifyNewSignIn(on: boolean): Promise<User> {
    const response = await apiClient.put<ApiResponse<User>>("/users/me/preferences", {
      notifyNewSignIn: on,
    });
    return response.data.data as User;
  },

  /** Delete the account (a tombstone, ADR-062). Ends every session. */
  async deleteAccount(): Promise<void> {
    await apiClient.delete("/users/me");
  },
};
