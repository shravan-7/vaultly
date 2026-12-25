"use client";

import Link from "next/link";
import { Tooltip } from "@base-ui/react/tooltip";

/** The chosen row, in the sidebar's lists: the page's own white, on the panel. */
export const rowTone = (current: boolean) =>
  current
    ? "bg-card dark:bg-muted text-foreground"
    : "text-muted-foreground hover:bg-muted hover:text-foreground";

/** A count beside a destination: something there waits. */
export function NavCount({ count, what }: { count: number; what: string }) {
  return (
    <span className="bg-warning-wash text-warning ml-auto rounded-full px-1.5 font-mono text-[12px] leading-[18px] tabular-nums">
      {count}
      <span className="sr-only"> {what}</span>
    </span>
  );
}

/**
 * One destination in the sidebar: an icon and a name, or on the narrow rail
 * the icon alone, with the name in a tooltip and a dot for a count.
 */
export function NavRow({
  href,
  label,
  icon: Icon,
  current,
  count = 0,
  what = "waiting",
  collapsed = false,
  onNavigate,
}: {
  href: string;
  label: string;
  icon: React.ComponentType<{ size?: number; strokeWidth?: number; className?: string }>;
  current: boolean;
  count?: number;
  /** What the count counts, for a screen reader. */
  what?: string;
  collapsed?: boolean;
  onNavigate?: (() => void) | undefined;
}) {
  const name = count > 0 ? `${label}, ${count} ${what}` : label;
  const icon = (
    <span aria-hidden="true" className="relative shrink-0">
      <Icon
        size={16}
        strokeWidth={1.75}
        className={current ? "text-sage" : "text-faint group-hover:text-muted-foreground"}
      />
      {collapsed && count > 0 && (
        <span className="bg-sage-fill absolute -top-1 -right-1.5 size-2 rounded-full" />
      )}
    </span>
  );
  const link = {
    href,
    ...(onNavigate ? { onClick: onNavigate } : {}),
    "aria-current": current ? ("page" as const) : undefined,
    className: `group flex h-11 items-center gap-2.5 rounded-lg text-[13.5px] font-medium transition-colors lg:h-[34px] ${
      collapsed ? "justify-center" : "px-2.5"
    } ${rowTone(current)}`,
  };
  if (!collapsed) {
    return (
      <Link {...link}>
        {icon}
        {label}
        {count > 0 && <NavCount count={count} what={what} />}
      </Link>
    );
  }
  return (
    <Tooltip.Root>
      <Tooltip.Trigger
        render={
          <Link {...link} aria-label={name}>
            {icon}
          </Link>
        }
      />
      <Tooltip.Portal>
        <Tooltip.Positioner side="right" sideOffset={8} className="z-50">
          <Tooltip.Popup className="bg-panel border-border text-foreground shadow-card rounded-lg border px-2.5 py-1.5 text-[13px]">
            {name}
          </Tooltip.Popup>
        </Tooltip.Positioner>
      </Tooltip.Portal>
    </Tooltip.Root>
  );
}
