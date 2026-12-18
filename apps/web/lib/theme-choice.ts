/**
 * Theme choice - the world the page wears, and who decides it
 *
 * Three states, not two: an explicit light, an explicit dark, and
 * "system" — the OS preference decides, live. The choice persists in
 * localStorage ("vaultly.theme"); "system" is stored as the key's
 * absence, which is exactly how the root layout's pre-paint script and
 * the OS-follow listener already read "no explicit choice" — no
 * migration needed for existing visitors.
 *
 * The store is external (localStorage + the DOM's dark class), so
 * seats subscribe rather than hold copies: a change in one seat (the
 * palette's quick flip, another tab) is seen by every other.
 */

export type ThemeChoice = "system" | "light" | "dark";

export const THEME_STORAGE_KEY = "vaultly.theme";

const CHANGE_EVENT = "vaultly:theme-changed";

/** The stored choice; anything unreadable or foreign reads as "system". */
export function getThemeChoice(): ThemeChoice {
  try {
    const stored = localStorage.getItem(THEME_STORAGE_KEY);
    return stored === "dark" || stored === "light" ? stored : "system";
  } catch {
    return "system";
  }
}

/** What "system" currently resolves to (needs the DOM). */
export function resolveTheme(choice: ThemeChoice): "light" | "dark" {
  if (choice !== "system") return choice;
  return window.matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
}

/** Wear a choice now (the class the pre-paint script also sets). */
export function applyTheme(choice: ThemeChoice): void {
  document.documentElement.classList.toggle("dark", resolveTheme(choice) === "dark");
}

/**
 * Subscribe to choice changes: this tab via the custom event, other
 * tabs via the browser's `storage` event (which same-tab writes don't
 * fire — hence both).
 */
export function subscribeTheme(onChange: () => void): () => void {
  window.addEventListener("storage", onChange);
  window.addEventListener(CHANGE_EVENT, onChange);
  return () => {
    window.removeEventListener("storage", onChange);
    window.removeEventListener(CHANGE_EVENT, onChange);
  };
}

/** Choose, persist, wear, and announce to every seat. */
export function setThemeChoice(choice: ThemeChoice): void {
  try {
    if (choice === "system") localStorage.removeItem(THEME_STORAGE_KEY);
    else localStorage.setItem(THEME_STORAGE_KEY, choice);
  } catch {
    // Private browsing: the choice still applies for this visit.
  }
  applyTheme(choice);
  window.dispatchEvent(new Event(CHANGE_EVENT));
}

/** The palette's quick flip: the explicit opposite of what's worn now. */
export function toggleTheme(): void {
  setThemeChoice(resolveTheme(getThemeChoice()) === "dark" ? "light" : "dark");
}
