/**
 * Shared class strings for the app's controls, so every page's buttons
 * and fields read as one system: 10px corners, mono only for secret values,
 * codes and addresses, blue for the one primary action, red only for
 * confirming what can't be undone (DESIGN.md).
 */

const buttonBase =
  "inline-flex h-11 shrink-0 items-center justify-center gap-2 rounded-lg px-4 text-base font-semibold transition-colors disabled:pointer-events-none disabled:opacity-50";

/** An icon button in the sidebar and the bar on a small screen. */
export const sidebarButton =
  "text-muted-foreground hover:bg-muted hover:text-foreground relative flex size-11 shrink-0 items-center justify-center rounded-lg transition-colors lg:size-10";

export const buttonStyles = {
  /** The page's one primary action. */
  primary: `${buttonBase} bg-primary text-primary-foreground hover:bg-primary-hover`,
  /** Secondary actions: hairline outline on the ground, never a filled neutral. */
  outline: `${buttonBase} border border-field bg-card text-foreground hover:border-faint`,
  /** Quiet tertiary actions inside rows and menus. */
  ghost: `${buttonBase} text-muted-foreground hover:bg-muted hover:text-foreground`,
  /** Confirms something that can't be taken back. */
  danger: `${buttonBase} border border-error/40 text-error hover:bg-error-wash`,
} as const;

/** Text input / textarea / select. */
export const fieldStyles =
  "bg-input border-field text-foreground placeholder:text-faint focus:border-brand w-full rounded-lg border px-3.5 py-2.5 text-base transition-colors focus-visible:outline-offset-0 disabled:cursor-not-allowed disabled:opacity-50 aria-[invalid=true]:border-error";

/** For what's read character by character: secret values, codes, keys, addresses. */
export const codeFieldStyles = `${fieldStyles} font-mono tabular-nums`;

/** The label above a field. */
export const labelStyles = "text-foreground block text-base leading-snug font-semibold";

/** Field-level validation text: a correction, not the irreversible mark. */
export const fieldErrorStyles = "text-error mt-1.5 text-sm";

/** The title of a part of a form: floated, since a browser draws a legend on the border. */
export const legendStyles =
  "text-foreground float-left mb-5 w-full text-xl font-semibold tracking-[-0.01em] [&+*]:clear-both";

/** What can be done with the rows that are ticked: stays in sight over a long list. */
export const selectionBar =
  "border-border bg-background shadow-card sticky top-16 z-20 flex flex-wrap items-center gap-2 rounded-xl border py-2.5 pr-3 pl-5 lg:top-4";
