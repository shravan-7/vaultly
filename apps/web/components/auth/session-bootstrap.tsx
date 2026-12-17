"use client";

import { useEffect } from "react";
import { authStore } from "@/lib/auth/store";
import { refreshAccessToken } from "@/lib/auth/refresh";
import { apiClient } from "@/services/api-client";
import type { User } from "@/types";

/**
 * SessionBootstrap - adopt the session a fresh tab already holds
 *
 * The client session (user, authenticated flag) lives in this tab's
 * sessionStorage, but the refresh cookie is shared by every tab. A new
 * tab on a protected route therefore passes the proxy's cookie check
 * yet boots with no client session, and every query stays disabled
 * behind loading skeletons forever.
 *
 * Mounted once in the app layout: when there is no session yet, spend
 * the shared cookie on a fresh access token and adopt the user it
 * belongs to. The token rides the bootstrap's own /users/me call
 * explicitly, because the request interceptor only attaches tokens
 * once a session exists — which is exactly what this establishes.
 *
 * Failure is quiet: a visit without a usable cookie never reaches the
 * app layout (the proxy redirects it to /signin first), so there is
 * nothing to bootstrap when the refresh is rejected.
 */
export function SessionBootstrap() {
  useEffect(() => {
    if (authStore.getState().isAuthenticated) return;
    let cancelled = false;
    void (async () => {
      try {
        const accessToken = await refreshAccessToken();
        const response = await apiClient.get<{ data: User }>("/users/me", {
          headers: { Authorization: `Bearer ${accessToken}` },
        });
        if (!cancelled) authStore.getState().setSession(accessToken, response.data.data);
      } catch {
        // The cookie was absent, expired, or revoked mid-flight: leave the
        // tab as the proxy left it.
      }
    })();
    return () => {
      cancelled = true;
    };
  }, []);
  return null;
}
