"use client";

import Link from "next/link";
import { Tooltip } from "@base-ui/react/tooltip";

/** The chosen row, in the sidebar's lists and in Settings. */
export const rowTone = (current: boolean) =>
  current ? "bg-brand-wash text-brand" : "text-foreground hover:bg-muted";

/** The icon in such a row. */
export const rowIcon = (current: boolean) => (current ? "text-brand" : "text-muted-foreground");

/** A count beside a destination: something there waits. */
export function NavCount({ count, what }: { count: number; what: string }) {
  return (
    <span className="bg-warning-wash text-warning ml-auto rounded-md px-1.5 text-xs leading-5 font-semibold tabular-nums">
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
      <Icon size={19} strokeWidth={1.75} className={rowIcon(current)} />
      {collapsed && count > 0 && (
        <span className="bg-primary absolute -top-1 -right-1.5 size-2 rounded-full" />
      )}
    </span>
  );
  const link = {
    href,
    ...(onNavigate ? { onClick: onNavigate } : {}),
    "aria-current": current ? ("page" as const) : undefined,
    className: `flex h-11 items-center gap-3 rounded-lg text-base font-semibold transition-colors ${
      collapsed ? "w-11 justify-center" : "px-3 lg:h-10"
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
          <Tooltip.Popup className="bg-panel border-border text-foreground shadow-card rounded-lg border px-2.5 py-1.5 text-sm">
            {name}
          </Tooltip.Popup>
        </Tooltip.Positioner>
      </Tooltip.Portal>
    </Tooltip.Root>
  );
}
