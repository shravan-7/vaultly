"use client";

import { useEffect } from "react";
import type { LoginRequest } from "@/types";
import { apiClient } from "@/services/api-client";
import { loginRequest, logoutRequest } from "./service";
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
 * cleared and the app hard-navigates to signin so interceptors and store reset cleanly.
 */
export async function logout(): Promise<void> {
  try {
    await logoutRequest();
  } catch {
    // Network/server failure during logout must not strand the user in a half-cleared state.
  } finally {
    authStore.getState().clearSession();
    if (typeof window !== "undefined") {
      window.location.assign("/signin");
    }
  }
}

/** The public consumer hook: read session state and invoke session actions. */
export function useSession() {
  const user = authStore((state) => state.user);
  const isAuthenticated = authStore((state) => state.isAuthenticated);
  return { user, isAuthenticated, login, logout };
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
