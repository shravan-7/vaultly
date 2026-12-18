import { isAxiosError } from "axios";
import { apiClient } from "./api-client";
import { ResendCooldownError } from "./auth";
import { swapSession } from "@/lib/auth/swap";
import type { ApiResponse, LoginResponse, User } from "@/types";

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

  /** Delete the account (a tombstone, ADR-062). Ends every session. */
  async deleteAccount(): Promise<void> {
    await apiClient.delete("/users/me");
  },
};
