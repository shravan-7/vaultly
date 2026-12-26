import { useEffect } from "react";
import { authStore } from "@/lib/auth/store";
import { isSessionOver, refreshAccessToken } from "@/lib/auth/refresh";
import { apiClient } from "@/services/api-client";
import type { User } from "@/types";

/** Between asks of an API that can't be reached. */
const FIRST_PAUSE_MS = 2_000;
const LAST_PAUSE_MS = 30_000;

/**
 * SessionBootstrap - adopt the session once the API can be reached
 *
 * The session is asked for before an app page opens (app/session.ts). When the
 * API doesn't answer then, the page opens anyway, and this asks again until it
 * does. A session that's over is handled by the interceptors, which lead to
 * sign-in. The token rides this one's own /users/me call explicitly: the
 * request interceptor only attaches tokens once a session exists.
 */
export function SessionBootstrap() {
  useEffect(() => {
    if (authStore.getState().isAuthenticated) return;
    let cancelled = false;
    void (async () => {
      for (let pause = FIRST_PAUSE_MS; !cancelled; pause = Math.min(pause * 2, LAST_PAUSE_MS)) {
        try {
          const accessToken = await refreshAccessToken();
          const response = await apiClient.get<{ data: User }>("/users/me", {
            headers: { Authorization: `Bearer ${accessToken}` },
          });
          if (!cancelled) authStore.getState().setSession(accessToken, response.data.data);
          return;
        } catch (err) {
          // Over: the interceptors have already led to sign-in.
          if (isSessionOver(err)) return;
        }
        await new Promise((resolve) => setTimeout(resolve, pause));
      }
    })();
    return () => {
      cancelled = true;
    };
  }, []);
  return null;
}
