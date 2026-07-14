import { apiClient } from "./api-client";
import type { RegisterRequest, RegisterResponse } from "@/types";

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
};
