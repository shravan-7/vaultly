/**
 * Shared class strings for the app shell's controls, so every page's
 * buttons and fields read as one system: 2px cut corners, mono for typed
 * values, indigo for the one primary action, red only for irreversible
 * confirmations (DESIGN.md: the Irreversible Red Rule).
 */

const buttonBase =
  "inline-flex h-10 shrink-0 items-center justify-center gap-2 rounded-sm px-4 text-[13px] font-semibold tracking-wide transition-colors disabled:pointer-events-none disabled:opacity-50";

export const buttonStyles = {
  /** The page's one primary action. */
  primary: `${buttonBase} bg-env-indigo text-env-cream hover:bg-env-indigo-bright`,
  /** Secondary actions: outline on the ink ground, never a filled neutral. */
  outline: `${buttonBase} border border-env-line text-env-cream-strong hover:border-env-cream-dim hover:bg-env-cream-faint hover:text-env-cream`,
  /** Quiet tertiary actions inside rows and menus. */
  ghost: `${buttonBase} font-medium text-env-cream-mid hover:bg-env-cream-faint hover:text-env-cream`,
  /** Confirms something that can't be taken back. */
  danger: `${buttonBase} border border-env-red text-env-red-ink hover:bg-env-red hover:text-env-cream`,
} as const;

/** Text input / textarea / select on the ink ground. */
export const fieldStyles =
  "env-num bg-env-ink border-env-line text-env-cream placeholder:text-env-cream-dim focus:border-env-indigo-bright w-full rounded-sm border px-3 py-2.5 text-[13px] transition-colors focus:outline-none disabled:cursor-not-allowed disabled:opacity-50 aria-[invalid=true]:border-env-red";

/** The mono microcap label above a field. */
export const labelStyles = "env-label block text-[10px]";

/** Field-level validation text: a correction, not the irreversible stamp. */
export const fieldErrorStyles = "env-num text-env-red-ink mt-1.5 text-[11.5px]";
