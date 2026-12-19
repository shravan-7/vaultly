import { apiClient } from "./api-client";
import type { ApiResponse } from "@/types";

/** A CLI waiting to be signed in (Slice 8.2, API ADR-066). */
export interface DeviceLoginRequest {
  userCode: string;
  /** "Vaultly CLI on Linux": what the terminal says it is, not proof. */
  client: string;
  ipAddress: string;
  /** Whether it came from the IP address this browser is using. */
  sameIp: boolean;
  createdAt: string;
  expiresAt: string;
}

const path = (code: string) => `/auth/device/${encodeURIComponent(code)}`;

/**
 * The CLI's browser sign-in: the person sees the request behind the code
 * their terminal shows, then approves it (after "Confirm it's you", which
 * the shared dialog asks for when the API says so) or denies it.
 */
export const deviceLoginService = {
  async lookup(code: string): Promise<DeviceLoginRequest> {
    const response = await apiClient.get<ApiResponse<DeviceLoginRequest>>(path(code));
    return response.data.data as DeviceLoginRequest;
  },
  async approve(code: string): Promise<void> {
    await apiClient.post(`${path(code)}/approve`);
  },
  async deny(code: string): Promise<void> {
    await apiClient.post(`${path(code)}/deny`);
  },
};
