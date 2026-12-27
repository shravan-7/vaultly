/**
 * Tabs look the same whatever they are underneath: a tablist, a group of
 * filter buttons or links. The chosen one carries a line and the full ink.
 */
export const tabBar =
  "relative -mx-4 flex gap-7 overflow-x-auto px-4 shadow-[inset_0_-1px_0_var(--border)] [scrollbar-width:none] sm:mx-0 sm:px-0";

export const tabStyle = (current: boolean) =>
  `inline-flex h-11 min-w-11 shrink-0 items-center justify-center gap-2 border-b-2 text-base font-semibold whitespace-nowrap transition-colors focus-visible:-outline-offset-2 ${
    current
      ? "border-brand text-foreground"
      : "text-muted-foreground hover:text-foreground border-transparent"
  }`;

/** One of a few ways to narrow a list, beneath a page's tabs. */
export const chipStyle = (on: boolean) =>
  `inline-flex h-11 shrink-0 lg:h-9 items-center gap-1.5 rounded-lg border px-3.5 text-sm font-medium whitespace-nowrap transition-colors ${
    on
      ? "border-brand bg-brand-wash text-brand"
      : "border-field text-foreground hover:bg-muted disabled:opacity-50 disabled:hover:bg-transparent"
  }`;
