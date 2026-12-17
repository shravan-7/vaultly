"use client";

import { useCallback, useSyncExternalStore } from "react";
import {
  getThemeChoice,
  setThemeChoice,
  subscribeTheme,
  type ThemeChoice,
} from "@/lib/theme-choice";

/** The server can't know the visitor's stored choice — it renders "system". */
function getServerChoice(): ThemeChoice {
  return "system";
}

/**
 * useThemeChoice - reactive seat for the three-way theme control
 *
 * The choice lives in external state (localStorage + the html class),
 * read through useSyncExternalStore: hydration renders the server
 * snapshot, then settles to the client's stored choice without a
 * mismatch, and every seat — this tab's and other tabs' — sees a
 * change the moment it happens.
 */
export function useThemeChoice() {
  const choice = useSyncExternalStore(subscribeTheme, getThemeChoice, getServerChoice);
  const choose = useCallback((next: ThemeChoice) => setThemeChoice(next), []);
  return { choice, choose };
}
