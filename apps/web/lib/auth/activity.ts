/**
 * When someone last used the app in this browser, shared by its tabs, for
 * signing out when idle (ADR-086). It outlives the tab, so a session left
 * overnight is still seen to be old. Without localStorage each tab keeps its
 * own.
 */
const KEY = "vaultly:last-active";

let own: number | null = null;

export function markActive(): void {
  own = Date.now();
  try {
    localStorage.setItem(KEY, String(own));
  } catch {
    // Storage is off or full: this tab's own time stands.
  }
}

/** Epoch ms, or null when nothing is known yet. */
export function lastActive(): number | null {
  try {
    const at = Number(localStorage.getItem(KEY));
    // A time ahead of the clock (it was set back) would never run out.
    if (at > 0) return Math.min(at, Date.now());
  } catch {
    // As above.
  }
  return own;
}
