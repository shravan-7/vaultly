"use client";

import { useEffect } from "react";
import type { LoginRequest, LoginResponse } from "@/types";
import { apiClient } from "@/services/api-client";
import { queryClient } from "@/lib/query-client";
import { useWorkspaceStore } from "@/lib/workspace/store";
import {
  completeGoogleRequest,
  loginRequest,
  logoutAllRequest,
  logoutRequest,
  passkeySignInRequest,
  verifyPasskeyRequest,
  verifyTwoFactorRequest,
} from "./service";
import { registerAuthInterceptors } from "./interceptors";
import { authStore } from "./store";
import { markActive } from "./activity";
import { leaveUnasked } from "@/lib/leave-guard";

/**
 * Establish a session: call the login endpoint, then store the access token
 * (in memory) and user. Throws on failure so the page can inspect the error.
 */
async function login(credentials: LoginRequest): Promise<LoginOutcome> {
  return adoptOutcome(await loginRequest(credentials));
}

/**
 * Finish a Google sign-in (Slice 4.6) with the callback's hand-off code.
 * Two-factor still applies, as after a password.
 */
export async function completeGoogleSignIn(code: string): Promise<LoginOutcome> {
  return adoptOutcome(await completeGoogleRequest(code));
}

function adoptOutcome(response: Awaited<ReturnType<typeof loginRequest>>): LoginOutcome {
  if ("mfaRequired" in response.data) {
    return { mfaToken: response.data.mfaToken, methods: response.data.methods };
  }
  adoptSession(response.data.accessToken, response.data.user);
  return { signedIn: true };
}

/**
 * How a password sign-in ended: signed in, or (two-factor on, Slice 4.2)
 * waiting for a code with {@link verifyTwoFactor}.
 */
export type LoginOutcome = { signedIn: true } | { mfaToken: string; methods: string[] };

/** Complete a sign-in challenge with an authenticator or backup code. */
async function verifyTwoFactor(mfaToken: string, code: string): Promise<void> {
  const response = await verifyTwoFactorRequest(mfaToken, code);
  adoptSession(response.data.accessToken, response.data.user);
}

/** Sign in with a passkey alone (Slice 12.2). */
async function signInWithPasskey(): Promise<void> {
  const response = await passkeySignInRequest();
  adoptSession(response.data.accessToken, response.data.user);
}

/** Complete a sign-in challenge with a passkey (Slice 12.2). */
async function verifyWithPasskey(mfaToken: string): Promise<void> {
  const response = await verifyPasskeyRequest(mfaToken);
  adoptSession(response.data.accessToken, response.data.user);
}

/** Adopt a session the API issued: signing in, or after a 2FA change. */
export function adoptSession(accessToken: string, user: LoginResponse["data"]["user"]): void {
  markActive();
  authStore.getState().setSession(accessToken, user);
}

/**
 * Tear down the session. Best-effort on the server call: local state is always
 * cleared and the app hard-navigates to signin so interceptors and store reset
 * cleanly — session, the workspace choice, and any cached workspace data.
 */
async function logout(): Promise<void> {
  try {
    await logoutRequest();
  } catch {
    // Network/server failure during logout must not strand the user in a half-cleared state.
  } finally {
    clearLocalSessionAndRedirect();
  }
}

/**
 * Sign out because nobody was using the app (ADR-086). Unsaved changes don't
 * hold it up: the page has to go. Signing in again comes back to it.
 */
export async function signOutIdle(): Promise<void> {
  const { pathname, search } = window.location;
  try {
    await logoutRequest();
  } catch {
    // As in logout().
  } finally {
    leaveUnasked();
    clearLocalSessionAndRedirect(
      `/signin?${new URLSearchParams({ ended: "idle", next: `${pathname}${search}` })}`,
    );
  }
}

/**
 * Sign out on every device: the API revokes every refresh token and cuts off
 * every access token already issued, including this one (API ADR-025).
 *
 * Unlike {@link logout}, a server failure is not papered over. Nothing was
 * revoked, so the other devices are still signed in; this one stays signed in
 * too, and the error is rethrown for the caller to report.
 */
export async function logoutEverywhere(): Promise<void> {
  await logoutAllRequest();
  clearLocalSessionAndRedirect();
}

/**
 * Forget the session in this tab (store, workspace choice, cached queries)
 * without calling the API. For when the server has already ended it, as a
 * password reset does (every session is revoked).
 */
export function forgetLocalSession(): void {
  authStore.getState().clearSession();
  useWorkspaceStore.getState().clearWorkspace();
  queryClient.clear();
}

/**
 * Reset everything this tab holds for the session and hard-navigate to
 * signin so interceptors start clean.
 */
function clearLocalSessionAndRedirect(to = "/signin"): void {
  forgetLocalSession();
  if (typeof window !== "undefined") {
    // A full page load on purpose (see above), from outside any component.
    window.location.assign(to);
  }
}

/** The public consumer hook: read session state and invoke session actions. */
export function useSession() {
  const user = authStore((state) => state.user);
  const isAuthenticated = authStore((state) => state.isAuthenticated);
  return {
    user,
    isAuthenticated,
    login,
    signInWithPasskey,
    verifyTwoFactor,
    verifyWithPasskey,
    logout,
    logoutEverywhere,
  };
}

/**
 * Client provider that wires the auth interceptors onto the shared `apiClient`
 * exactly once on mount. Carries no UI and holds no state of its own.
 */
export function SessionProvider({ children }: { children: React.ReactNode }) {
  useEffect(() => {
    registerAuthInterceptors(apiClient);
  }, []);
  return <>{children}</>;
}
