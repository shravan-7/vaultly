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
 * A correct password for an account with two-factor on (Slice 4.2): no
 * session yet, a challenge the second step completes.
 */
export interface LoginResponse2FARequired {
  data: {
    mfaRequired: true;
    mfaToken: string;
    methods: string[];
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
 * Refresh token response. The access token's own expiry lives inside the JWT
 * `exp` claim (decoded client-side by the session module), so only the token
 * itself is returned here. (The API also sends a refresh-token `expiresAt`; the
 * client does not consume it — a doomed refresh is handled via the 401 path.)
 */
export interface RefreshResponse {
  data: {
    accessToken: string;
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
