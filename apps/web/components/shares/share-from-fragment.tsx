"use client";

import { useSyncExternalStore } from "react";
import { PublicShareView } from "./public-share-view";

/** Another link pasted into the same tab changes the fragment alone. */
function onHashChange(changed: () => void) {
  window.addEventListener("hashchange", changed);
  return () => window.removeEventListener("hashchange", changed);
}

/** The share link whose token is in the URL's fragment. */
export function ShareFromFragment() {
  const token = useSyncExternalStore(
    onHashChange,
    () => window.location.hash.slice(1),
    () => null,
  );
  return token === null ? null : <PublicShareView key={token} token={token} />;
}
