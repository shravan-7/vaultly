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
 * path ("/invite"), else null. Anything that could leave the site
 * ("//evil.test", "https://…", "/\\evil.test") is refused: no open redirect.
 */
export function safeNextPath(location: Location): string | null {
  const next = new URLSearchParams(location.search).get("next");
  if (!next || !next.startsWith("/") || next.startsWith("//") || next.includes("\\")) return null;
  return next;
}
