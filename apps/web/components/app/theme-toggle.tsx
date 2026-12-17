"use client";

import { Moon, Sun } from "lucide-react";

/**
 * ThemeToggle - flip the world between dark pastel and quiet paper
 *
 * The choice is written to localStorage ("vaultly.theme") and applied
 * immediately by toggling the `dark` class; the root layout's inline
 * script reads the same key before first paint, so nothing flashes.
 * Until a choice is made, the OS preference stands.
 *
 * The icon is chosen in CSS (`dark:hidden` / `hidden dark:block`), so
 * server and client render identically with no hydration state.
 */

const STORAGE_KEY = "vaultly.theme";

/** Flip the theme from anywhere (the toggle, the palette, future triggers). */
export function toggleTheme() {
  const root = document.documentElement;
  const next = !root.classList.contains("dark");
  root.classList.toggle("dark", next);
  try {
    localStorage.setItem(STORAGE_KEY, next ? "dark" : "light");
  } catch {
    // Private browsing: the flip still works for this visit.
  }
}

export function ThemeToggle({ className = "" }: { className?: string }) {
  return (
    <button
      type="button"
      onClick={toggleTheme}
      aria-label="Toggle light or dark theme"
      title="Toggle theme"
      className={`text-faint hover:bg-muted hover:text-foreground flex size-11 items-center justify-center rounded-lg transition-colors sm:size-8 ${className}`}
    >
      <Sun size={15} strokeWidth={1.75} aria-hidden="true" className="hidden dark:block" />
      <Moon size={15} strokeWidth={1.75} aria-hidden="true" className="dark:hidden" />
    </button>
  );
}
