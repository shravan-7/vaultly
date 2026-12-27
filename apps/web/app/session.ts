import { redirect } from "@tanstack/react-router";
import {
  REFRESH_PATH,
  REFRESH_SUPERSEDED_MAX_RETRIES,
  REFRESH_SUPERSEDED_RETRY_MS,
} from "@/lib/auth/constants";
import { authStore } from "@/lib/auth/store";
import { ME_QUERY_KEY } from "@/lib/account/hooks";
import { queryClient } from "@/lib/query-client";
import { API_BASE_URL } from "@/lib/api-base-url";
import { sameSitePath } from "@/lib/use-location";
import type { RefreshResponse, User } from "@/types";

/**
 * Whether there's a session, asked before a page opens (ADR-104). The session
 * cookie can't be read by any script, so the API is asked to renew it. Every
 * page load does that anyway, for its access token, so an app page costs
 * nothing extra. Asked directly, not through the API client: its interceptors
 * would load /signin and lose the way back.
 */
type Answer = "open" | "over" | "unknown";

/** Long enough for a slow connection; the page doesn't wait forever. */
const PATIENCE_MS = 5_000;

let asking: Promise<Answer> | null = null;

async function renew(): Promise<Answer> {
  const signal = AbortSignal.timeout(PATIENCE_MS);
  try {
    for (let attempt = 0; ; attempt++) {
      const res = await fetch(`${API_BASE_URL}${REFRESH_PATH}`, {
        method: "POST",
        credentials: "include",
        // Finishes when the page is left meanwhile, so the new cookie arrives.
        keepalive: true,
        signal,
      });
      if (res.ok) {
        const { data } = (await res.json()) as RefreshResponse;
        return await adopt(data.accessToken, signal);
      }
      if (res.status === 401 || res.status === 403) return "over";
      // Another tab renewed it a moment ago: ask with the cookie it was given.
      if (res.status !== 409 || attempt >= REFRESH_SUPERSEDED_MAX_RETRIES) return "unknown";
      await new Promise((resolve) => setTimeout(resolve, REFRESH_SUPERSEDED_RETRY_MS));
    }
  } catch {
    return "unknown";
  }
}

async function adopt(accessToken: string, signal: AbortSignal): Promise<Answer> {
  const session = authStore.getState();
  if (session.isAuthenticated) {
    session.setAccessToken(accessToken);
    return "open";
  }
  const me = await fetch(`${API_BASE_URL}/users/me`, {
    headers: { Authorization: `Bearer ${accessToken}` },
    signal,
  });
  if (!me.ok) return "unknown";
  const user = ((await me.json()) as { data: User }).data;
  // What the gates ask before they show a page: here already, so not asked twice.
  queryClient.setQueryData(ME_QUERY_KEY, user);
  session.setSession(accessToken, user);
  return "open";
}

/** Whether there's a session; asked once per page load, and again after it ended. */
function sessionAnswer(): Promise<Answer> {
  if (authStore.getState().accessToken) return Promise.resolve("open");
  asking ??= renew().finally(() => {
    asking = null;
  });
  return asking;
}

/**
 * Whether anyone has signed in with this browser. Not the session, which only
 * the API can tell; it saves asking for people who plainly have none.
 */
const SEEN = "vaultly.signed-in";

export function rememberSignIns(): void {
  authStore.subscribe(({ isAuthenticated }) => {
    try {
      if (isAuthenticated) localStorage.setItem(SEEN, "1");
      else localStorage.removeItem(SEEN);
    } catch {
      // Private browsing: the sign-in page asks each time.
    }
  });
}

function neverSignedIn(): boolean {
  try {
    return localStorage.getItem(SEEN) === null;
  } catch {
    return false;
  }
}

/** An app page: without a session, sign in first and come back. */
export async function requireSession(href: string): Promise<void> {
  // "unknown": the API is away. The shell says so and keeps asking.
  if ((await sessionAnswer()) !== "over") return;
  authStore.getState().clearSession();
  // Home is where signing in leads anyway.
  const next = href === "/dashboard" ? "" : `?next=${encodeURIComponent(href)}`;
  throw redirect({ href: `/signin${next}` });
}

/** The sign-in and sign-up pages: whoever is signed in goes on. */
export async function skipIfSignedIn(search: string): Promise<void> {
  if (neverSignedIn()) return;
  const answer = await sessionAnswer();
  if (answer === "open") {
    const next = new URLSearchParams(search).get("next");
    throw redirect({ href: sameSitePath(next, window.location.origin) ?? "/dashboard" });
  }
  if (answer === "over") authStore.getState().clearSession();
}
