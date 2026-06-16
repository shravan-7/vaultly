import type { User } from "../entities/user";
import type { ApiResponse } from "./common";

/**
 * Login request payload.
 */
export interface LoginRequest {
  email: string;
  password: string;
}

/**
 * Login response containing access token and user.
 */
export interface LoginResponse {
  data: {
    accessToken: string;
    user: User;
  };
}

/**
 * 2FA required response during login flow.
 */
export interface LoginResponse2FARequired {
  data: {
    requires2fa: true;
    method: "totp" | "email";
    sessionToken: string;
  };
}

/**
 * Register request payload.
 */
export interface RegisterRequest {
  email: string;
  password: string;
  fullName: string;
}

/**
 * Register response containing created user.
 */
export interface RegisterResponse {
  data: {
    user: User;
    message: string;
  };
}

/**
 * Refresh token response.
 */
export interface RefreshResponse {
  data: {
    accessToken: string;
    expiresAt: string;
  };
}

/**
 * Logout response.
 */
export type LogoutResponse = ApiResponse<{ message: string }>;

/**
 * Verify email request.
 */
export interface VerifyEmailRequest {
  token: string;
}

/**
 * Magic link request.
 */
export interface MagicLinkRequest {
  email: string;
}

/**
 * 2FA TOTP verify request.
 */
export interface TwoFactorVerifyRequest {
  code: string;
  sessionToken?: string;
}
