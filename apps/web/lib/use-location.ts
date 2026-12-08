"use client";

import { useSyncExternalStore } from "react";

const noSubscription = () => () => {};

/**
 * Read a value from `window.location` during render without an effect.
 * Returns null on the server and during hydration, then the real value, so
 * server and client markup agree. It doesn't track later URL changes; the
 * pages that use it read the URL once, on arrival.
 */
export function useLocationValue<T>(read: (location: Location) => T): T | null {
  return useSyncExternalStore(
    noSubscription,
    () => read(window.location),
    () => null,
  );
}

/** A `#key=value` parameter from the URL fragment ("" if absent). */
export function fragmentParam(location: Location, key: string): string {
  return new URLSearchParams(location.hash.slice(1)).get(key) ?? "";
}

/**
 * The `?next=` path to return to after signing in, if it is a same-site
 * path ("/invite"), else null: no open redirect. Rather than pattern-match
 * the tricks ("//evil.test", "/\\evil.test", "/\t/evil.test", which URL
 * parsing turns into "//evil.test"), the value is resolved the way the
 * browser would resolve it, and kept only if it stays on this origin. Control
 * characters are refused outright.
 */
export function safeNextPath(location: Location): string | null {
  return sameSitePath(new URLSearchParams(location.search).get("next"), location.origin);
}

/** `next` if it is a path on `origin` (see {@link safeNextPath}), else null. */
export function sameSitePath(next: string | null, origin: string): string | null {
  if (!next || !next.startsWith("/") || /[\u0000-\u001f\u007f\\]/.test(next)) return null;
  try {
    const url = new URL(next, origin);
    // Same origin, and still a single-slash path after normalization:
    // "/..//evil.test" stays on this origin but normalizes to
    // "//evil.test", which a navigation would read as another host.
    if (url.origin !== origin || url.pathname.startsWith("//")) return null;
    return `${url.pathname}${url.search}`;
  } catch {
    return null;
  }
}
