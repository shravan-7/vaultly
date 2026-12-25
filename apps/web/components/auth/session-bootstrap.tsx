"use client";

import { useEffect } from "react";
import { authStore } from "@/lib/auth/store";
import { isSessionOver, refreshAccessToken } from "@/lib/auth/refresh";
import { API_BASE_URL, apiClient } from "@/services/api-client";
import type { RefreshResponse, User } from "@/types";

/** Between asks of an API that can't be reached. */
const FIRST_PAUSE_MS = 2_000;
const LAST_PAUSE_MS = 30_000;

/**
 * SessionBootstrap - adopt the session a fresh tab already holds
 *
 * The client session (user, authenticated flag) lives in this tab's
 * sessionStorage, but the refresh cookie is shared by every tab. A new
 * tab on a protected route therefore passes the proxy's cookie check
 * yet boots with no client session, and every query stays disabled
 * behind loading skeletons forever.
 *
 * Mounted in the app layout (default) and, `quiet`, on the auth pages, to
 * send someone already in straight on.
 *
 * In the default mode a dead refresh cookie clears the session and
 * hard-navigates to /signin via the interceptors — right behind the app
 * gate. In `quiet` mode the probe is a raw fetch instead: the same
 * 401 through the interceptor would throw a signed-out visitor off a
 * public page. The token rides the bootstrap's own /users/me call
 * explicitly, because the request interceptor only attaches tokens
 * once a session exists — which is exactly what this establishes.
 * Failure is quiet in both modes: on public pages there was never a
 * gate to fail. In the app, an API that can't be reached is asked again
 * until it answers.
 */
export function SessionBootstrap({ quiet = false }: { quiet?: boolean }) {
  useEffect(() => {
    if (authStore.getState().isAuthenticated) return;
    let cancelled = false;
    void (async () => {
      for (let pause = FIRST_PAUSE_MS; !cancelled; pause = Math.min(pause * 2, LAST_PAUSE_MS)) {
        try {
          const accessToken = quiet ? await probeRefreshQuietly() : await refreshAccessToken();
          const response = await apiClient.get<{ data: User }>("/users/me", {
            headers: { Authorization: `Bearer ${accessToken}` },
          });
          if (!cancelled) authStore.getState().setSession(accessToken, response.data.data);
          return;
        } catch (err) {
          // The cookie was absent, expired, or revoked mid-flight. In the app
          // shell the interceptors have already handled the dead-cookie case;
          // quietly, the tab simply stays as it started.
          if (quiet || isSessionOver(err)) return;
        }
        await new Promise((resolve) => setTimeout(resolve, pause));
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [quiet]);
  return null;
}

/** Exchange the refresh cookie for an access token without the session
 *  interceptors: their refresh-401 handler navigates to /signin, which a
 *  public page must never do to its visitor. */
async function probeRefreshQuietly(): Promise<string> {
  const response = await fetch(`${API_BASE_URL}/auth/refresh`, {
    method: "POST",
    credentials: "include",
  });
  if (!response.ok) throw new Error("no usable refresh cookie");
  const { data } = (await response.json()) as RefreshResponse;
  return data.accessToken;
}
