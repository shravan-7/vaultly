/**
 * Tabs look the same whatever they are underneath: a tablist, a group of
 * filter buttons or links. The chosen one carries a line and the full ink.
 */
export const tabBar =
  "border-border -mx-4 flex gap-5 overflow-x-auto border-b px-4 [scrollbar-width:none] sm:mx-0 sm:px-0";

export const tabStyle = (current: boolean) =>
  `-mb-px inline-flex h-10 shrink-0 items-center gap-1.5 border-b-2 text-[14px] font-medium whitespace-nowrap transition-colors focus-visible:-outline-offset-2 ${
    current
      ? "border-sage text-foreground"
      : "text-muted-foreground hover:text-foreground border-transparent"
  }`;
