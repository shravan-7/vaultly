import { apiClient } from "@/services/api-client";
import type {
  LoginRequest,
  LoginResponse,
  LoginResponse2FARequired,
  RefreshResponse,
} from "@/types";
import { REFRESH_PATH } from "./constants";
import { getPasskey, type PasskeyPrompt } from "./webauthn";

/**
 * Thin HTTP wrappers over the session endpoints. These throw on any non-2xx
 * (axios default); the interceptors and actions decide what to do with that.
 * The refresh token travels in the HttpOnly `vaultly_refresh` cookie via
 * `withCredentials`, so the refresh call needs no body.
 */

export async function loginRequest(
  credentials: LoginRequest,
): Promise<LoginResponse | LoginResponse2FARequired> {
  const response = await apiClient.post<LoginResponse | LoginResponse2FARequired>(
    "/auth/login",
    credentials,
  );
  return response.data;
}

/** Email a code for a sign-in challenge (Slice 4.3). */
export async function sendTwoFactorCodeRequest(mfaToken: string): Promise<void> {
  await apiClient.post("/auth/2fa/email/send", { mfaToken });
}

/** The second sign-in step: a challenge and an authenticator or backup code. */
export async function verifyTwoFactorRequest(
  mfaToken: string,
  code: string,
): Promise<LoginResponse> {
  const response = await apiClient.post<LoginResponse>("/auth/2fa/verify", { mfaToken, code });
  return response.data;
}

/** Sign in with a passkey, no email or password (Slice 12.2). */
export async function passkeySignInRequest(): Promise<LoginResponse> {
  const begin = await apiClient.post<{ data: PasskeyPrompt }>("/auth/passkeys/signin/begin");
  const { token, options } = begin.data.data;
  const credential = await getPasskey(options);
  const response = await apiClient.post<LoginResponse>("/auth/passkeys/signin/finish", {
    token,
    credential,
  });
  return response.data;
}

/** The second sign-in step with a passkey (Slice 12.2). */
export async function verifyPasskeyRequest(mfaToken: string): Promise<LoginResponse> {
  const begin = await apiClient.post<{ data: PasskeyPrompt }>("/auth/2fa/passkey/begin", {
    mfaToken,
  });
  const { token, options } = begin.data.data;
  const credential = await getPasskey(options);
  const response = await apiClient.post<LoginResponse>("/auth/2fa/passkey/verify", {
    mfaToken,
    token,
    credential,
  });
  return response.data;
}

/**
 * Collect a Google sign-in (Slice 4.6): the hand-off code the API's callback
 * passed in the URL fragment. Answers like a password sign-in: a session, or
 * a two-factor challenge.
 */
export async function completeGoogleRequest(
  code: string,
): Promise<LoginResponse | LoginResponse2FARequired> {
  const response = await apiClient.post<LoginResponse | LoginResponse2FARequired>(
    "/auth/oauth/complete",
    { code },
  );
  return response.data;
}

export async function logoutRequest(): Promise<void> {
  await apiClient.post("/auth/logout");
}

/** End every session the user has, on every device (API ADR-025). */
export async function logoutAllRequest(): Promise<void> {
  await apiClient.post("/auth/logout-all");
}

/** Exchange the refresh cookie for a new access token; throws on failure. */
export async function refreshRequest(): Promise<string> {
  const response = await apiClient.post<RefreshResponse>(REFRESH_PATH, {});
  return response.data.data.accessToken;
}
