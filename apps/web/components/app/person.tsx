import type { ReactNode } from "react";
import { initialsFor } from "@/lib/initials";

/**
 * Person - someone in a list: their initials and name, with what else
 * matters about them under it.
 */
export function Person({
  name,
  email,
  marks,
  children,
}: {
  /** Empty for someone who never gave one: the address stands in. */
  name: string;
  email: string;
  /** Small words beside the name ("You"). */
  marks?: ReactNode;
  children?: ReactNode;
}) {
  return (
    <div className="flex min-w-0 items-center gap-3">
      <span
        aria-hidden="true"
        className="sage-avatar size-8 shrink-0 text-[12px] tracking-[0.04em] uppercase"
      >
        {initialsFor(name, email)}
      </span>
      <div className="min-w-0">
        <p className="flex min-w-0 items-center gap-2 leading-snug">
          <span className="text-foreground truncate text-[14px] font-medium">{name || email}</span>
          {marks}
        </p>
        {children && (
          <div className="text-muted-foreground truncate text-[13px] leading-snug">{children}</div>
        )}
      </div>
    </div>
  );
}
