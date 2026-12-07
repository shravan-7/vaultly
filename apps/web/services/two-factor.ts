import { apiClient } from "./api-client";
import type { ApiResponse, LoginResponse } from "@/types";

/** Two-factor settings (Slice 4.2, API ADR-049). Not workspace-scoped. */
export interface TwoFactorStatus {
  totpEnabled: boolean;
  backupCodesLeft: number;
}

export interface TOTPSetup {
  /** Base32, for typing into an authenticator by hand. */
  secret: string;
  /** otpauth:// URI, for the QR code. */
  uri: string;
}

/**
 * The answer to a change: backup codes (shown once), and, after turning
 * two-factor on or off (which ends every session), this client's new one.
 */
export interface TwoFactorChanged {
  backupCodes?: string[];
  session?: LoginResponse["data"];
}

export const twoFactorService = {
  async status(): Promise<TwoFactorStatus> {
    const response = await apiClient.get<ApiResponse<TwoFactorStatus>>("/auth/2fa");
    return response.data.data as TwoFactorStatus;
  },

  async setup(password: string): Promise<TOTPSetup> {
    const response = await apiClient.post<ApiResponse<TOTPSetup>>("/auth/2fa/totp/setup", {
      password,
    });
    return response.data.data as TOTPSetup;
  },

  async enable(code: string): Promise<TwoFactorChanged> {
    const response = await apiClient.post<ApiResponse<TwoFactorChanged>>("/auth/2fa/totp/enable", {
      code,
    });
    return response.data.data as TwoFactorChanged;
  },

  async disable(password: string, code: string): Promise<TwoFactorChanged> {
    const response = await apiClient.post<ApiResponse<TwoFactorChanged>>("/auth/2fa/totp/disable", {
      password,
      code,
    });
    return response.data.data as TwoFactorChanged;
  },

  async regenerate(password: string, code: string): Promise<TwoFactorChanged> {
    const response = await apiClient.post<ApiResponse<TwoFactorChanged>>("/auth/2fa/backup-codes", {
      password,
      code,
    });
    return response.data.data as TwoFactorChanged;
  },
};
