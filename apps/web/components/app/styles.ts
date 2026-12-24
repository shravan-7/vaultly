/**
 * Shared class strings for the app's controls, so every page's buttons
 * and fields read as one system: crisp 8px radii, mono only for secret values,
 * codes and addresses,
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
  outline: `${buttonBase} border border-field text-foreground hover:bg-muted hover:border-faint`,
  /** Quiet tertiary actions inside rows and menus. */
  ghost: `${buttonBase} text-muted-foreground hover:bg-muted hover:text-foreground`,
  /** Confirms something that can't be taken back. */
  danger: `${buttonBase} border border-error/40 text-error hover:bg-error-wash`,
} as const;

/** Text input / textarea / select. */
export const fieldStyles =
  "bg-input border-field text-foreground placeholder:text-faint focus:border-sage w-full rounded-lg border px-3 py-2.5 text-[13px] transition-colors focus:outline-none disabled:cursor-not-allowed disabled:opacity-50 aria-[invalid=true]:border-error";

/** For what's read character by character: secret values, codes, keys, addresses. */
export const codeFieldStyles = `${fieldStyles} font-mono tabular-nums`;

/** The label above a field. */
export const labelStyles = "text-foreground block text-[13px] leading-snug font-medium";

/** Field-level validation text: a correction, not the irreversible mark. */
export const fieldErrorStyles = "text-error mt-1.5 text-[13px]";

/** A fieldset's title inside its card: floated, since a browser draws a legend on the border. */
export const legendStyles =
  "text-foreground float-left w-full text-[15px] font-semibold [&+*]:clear-both";
