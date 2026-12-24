"use client";

import { useSyncExternalStore } from "react";

/** Another link pasted into the same tab changes the fragment alone. */
function onHashChange(changed: () => void) {
  window.addEventListener("hashchange", changed);
  return () => window.removeEventListener("hashchange", changed);
}

/** What follows the # in the address, or null until the browser says. The server never sees it (ADR-086). */
export function useFragment(): string | null {
  return useSyncExternalStore(
    onHashChange,
    () => window.location.hash.slice(1),
    () => null,
  );
}
