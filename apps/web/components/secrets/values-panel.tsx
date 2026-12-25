import type { ReactNode } from "react";
import { Eye, EyeOff } from "lucide-react";

/**
 * ValuesPanel - the box a secret's values are in
 *
 * Its first line says whether they're open, with the button that changes it.
 * Open, the box is in the accent color: it should be plain from across the
 * room that a secret is on the screen.
 */
export function ValuesPanel({
  open,
  title,
  action,
  children,
}: {
  open: boolean;
  title: ReactNode;
  action?: ReactNode;
  children: ReactNode;
}) {
  const Icon = open ? Eye : EyeOff;
  return (
    <div
      className={`bg-card overflow-hidden rounded-2xl border-[1.5px] ${
        open ? "border-brand reveal" : "border-border"
      }`}
    >
      <div
        className={`flex min-h-17 flex-wrap items-center gap-x-3 gap-y-2 py-3 pr-3 pl-4 sm:pl-6 ${
          open ? "bg-brand-wash text-brand" : "bg-muted text-muted-foreground"
        }`}
      >
        <Icon size={19} strokeWidth={1.75} aria-hidden="true" className="shrink-0" />
        <div className="min-w-0 flex-1 basis-40">{title}</div>
        {action}
      </div>
      {children}
    </div>
  );
}

/** One value's line: its name, the value, and what can be done with it. */
export const valueRow =
  "grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-4 gap-y-0.5 py-1.5 pr-2 pl-4 min-h-13 sm:grid-cols-[132px_minmax(0,1fr)_auto] sm:pl-6";
export const valueName =
  "text-muted-foreground col-span-2 pt-1.5 text-base break-words sm:col-span-1 sm:pt-0";
