"use client";

import { useEffect } from "react";

/**
 * useDocumentTitle - name the tab after where you are
 *
 * Client-side because the entity's name arrives with the data, not the
 * route: a vault's tab reads the vault's name, a secret's the secret's
 * label. Restores the route's own title on unmount, so the next page
 * starts from its metadata, not a stale name.
 */
export function useDocumentTitle(title: string | undefined) {
  useEffect(() => {
    if (title === undefined) return;
    const previous = document.title;
    document.title = `${title} | Vaultly`;
    return () => {
      document.title = previous;
    };
  }, [title]);
}
