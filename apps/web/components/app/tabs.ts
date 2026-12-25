/**
 * Tabs look the same whatever they are underneath: a tablist, a group of
 * filter buttons or links. The chosen one carries a line and the full ink.
 */
export const tabBar =
  "-mx-4 flex gap-7 overflow-x-auto px-4 shadow-[inset_0_-1px_0_var(--border)] [scrollbar-width:none] sm:mx-0 sm:px-0";

export const tabStyle = (current: boolean) =>
  `inline-flex h-11 shrink-0 items-center gap-2 border-b-2 text-base font-semibold whitespace-nowrap transition-colors focus-visible:-outline-offset-2 ${
    current
      ? "border-brand text-foreground"
      : "text-muted-foreground hover:text-foreground border-transparent"
  }`;
