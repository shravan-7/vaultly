"use client";

import { useEffect } from "react";
import type { LoginRequest } from "@/types";
import { apiClient } from "@/services/api-client";
import { queryClient } from "@/lib/query-client";
import { useWorkspaceStore } from "@/lib/workspace/store";
import { loginRequest, logoutAllRequest, logoutRequest } from "./service";
import { registerAuthInterceptors } from "./interceptors";
import { authStore } from "./store";

/**
 * Establish a session: call the login endpoint, then store the access token
 * (in memory) and user. Throws on failure so the page can inspect the error.
 */
export async function login(credentials: LoginRequest): Promise<void> {
  const response = await loginRequest(credentials);
  authStore.getState().setSession(response.data.accessToken, response.data.user);
}

/**
 * Tear down the session. Best-effort on the server call: local state is always
 * cleared and the app hard-navigates to signin so interceptors and store reset
 * cleanly — session, the workspace choice, and any cached workspace data.
 */
export async function logout(): Promise<void> {
  try {
    await logoutRequest();
  } catch {
    // Network/server failure during logout must not strand the user in a half-cleared state.
  } finally {
    clearLocalSessionAndRedirect();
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
function clearLocalSessionAndRedirect(): void {
  forgetLocalSession();
  if (typeof window !== "undefined") {
    window.location.assign("/signin");
  }
}

/** The public consumer hook: read session state and invoke session actions. */
export function useSession() {
  const user = authStore((state) => state.user);
  const isAuthenticated = authStore((state) => state.isAuthenticated);
  return { user, isAuthenticated, login, logout, logoutEverywhere };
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
