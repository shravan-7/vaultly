/**
 * Shared class strings for the app's controls, so every page's buttons
 * and fields read as one system: crisp 8px radii, mono for typed values,
 * the sage pastel for the one primary action, red only for irreversible
 * confirmations (DESIGN.md). Surfaces are flat — hairlines, no shadow
 * except cards that float.
 */

const buttonBase =
  "inline-flex h-10 shrink-0 items-center justify-center gap-2 rounded-lg px-4 text-[13px] font-medium transition-colors disabled:pointer-events-none disabled:opacity-50";

export const buttonStyles = {
  /** The page's one primary action: the sage pill — the extreme object,
   * lightest on charcoal, darkest on paper (DESIGN.md). */
  primary: `${buttonBase} bg-sage-pill text-sage-pill-foreground hover:bg-sage-pill-hover`,
  /** Secondary actions: hairline outline on the ground, never a filled neutral. */
  outline: `${buttonBase} border border-border text-foreground hover:bg-muted hover:border-faint`,
  /** Quiet tertiary actions inside rows and menus. */
  ghost: `${buttonBase} text-muted-foreground hover:bg-muted hover:text-foreground`,
  /** Confirms something that can't be taken back. */
  danger: `${buttonBase} border border-error/40 text-error hover:bg-error-wash`,
} as const;

/** Text input / textarea / select. */
export const fieldStyles =
  "font-mono tabular-nums bg-input border-border text-foreground placeholder:text-faint focus:border-sage w-full rounded-lg border px-3 py-2.5 text-[13px] transition-colors focus:outline-none disabled:cursor-not-allowed disabled:opacity-50 aria-[invalid=true]:border-error";

/** The microcap label above a field. */
export const labelStyles = "microcap block";

/** Field-level validation text: a correction, not the irreversible mark. */
export const fieldErrorStyles = "font-mono tabular-nums text-error mt-1.5 text-[11.5px]";
