import { isAxiosError } from "axios";
import { apiClient } from "./api-client";
import type { RegisterRequest, RegisterResponse, User } from "@/types";

/**
 * Non-session auth endpoints. Account registration does not establish a session
 * (the user signs in separately after registering), so it lives here rather than
 * inside the session module. Session lifecycle — login, logout, refresh — is
 * owned by `lib/auth`.
 */
export const authService = {
  async register(data: RegisterRequest): Promise<RegisterResponse> {
    const response = await apiClient.post<RegisterResponse>("/auth/register", data);
    return response.data;
  },

  /**
   * Ask for a password-reset email. The API answers the same for every
   * address, so this resolves whether or not an account exists.
   */
  async requestPasswordReset(email: string): Promise<void> {
    await apiClient.post("/auth/password-reset/request", { email });
  },

  /**
   * Spend an emailed reset token on a new password. The API signs out every
   * session, including this browser's.
   */
  async resetPassword(token: string, password: string): Promise<void> {
    await apiClient.post("/auth/password-reset/confirm", { token, password });
  },

  /** The signed-in user as the API sees them now (e.g. after verifying). */
  async me(): Promise<User> {
    const response = await apiClient.get<{ data: User }>("/users/me");
    return response.data.data;
  },

  /** Spend an emailed verification token. Works signed in or out. */
  async verifyEmail(token: string): Promise<User> {
    const response = await apiClient.post<{ data: { user: User } }>("/auth/verify-email", {
      token,
    });
    return response.data.data.user;
  },

  /**
   * Email the signed-in user a fresh verification link. Throws
   * {@link ResendCooldownError} within a minute of the last email (API 429).
   */
  async resendVerification(): Promise<void> {
    try {
      await apiClient.post("/auth/email-verification/resend", {});
    } catch (err) {
      if (isAxiosError(err) && err.response?.status === 429) {
        const seconds = Number(err.response.headers["retry-after"]);
        throw new ResendCooldownError(Number.isFinite(seconds) && seconds > 0 ? seconds : 60);
      }
      throw err;
    }
  },
};

/** A verification email went out recently; wait `seconds` before another. */
export class ResendCooldownError extends Error {
  constructor(readonly seconds: number) {
    super(`Wait ${seconds}s before asking for another email.`);
    this.name = "ResendCooldownError";
  }
}
