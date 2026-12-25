import { useCallback, useSyncExternalStore } from "react";
import {
  getThemeChoice,
  setThemeChoice,
  subscribeTheme,
  type ThemeChoice,
} from "@/lib/theme-choice";

/**
 * useThemeChoice - reactive seat for the three-way theme control
 *
 * The choice lives in external state (localStorage + the html class),
 * read through useSyncExternalStore: every seat — this tab's and other
 * tabs' — sees a change the moment it happens.
 */
export function useThemeChoice() {
  const choice = useSyncExternalStore(subscribeTheme, getThemeChoice);
  const choose = useCallback((next: ThemeChoice) => setThemeChoice(next), []);
  return { choice, choose };
}
