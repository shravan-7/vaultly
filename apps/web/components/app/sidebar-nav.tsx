"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { NAV_ENTRIES, isCurrentPath } from "./nav-entries";

/**
 * SidebarNav - the primary destinations
 *
 * Icon + label rows at product register: the current route carries the
 * seal (indigo fill), everything else stays quiet until hovered.
 */
export function SidebarNav({ onNavigate }: { onNavigate?: () => void }) {
  const pathname = usePathname();

  return (
    <nav className="flex flex-col gap-1" aria-label="Main">
      {NAV_ENTRIES.map(({ href, label, icon: Icon }) => {
        const current = isCurrentPath(pathname, href);
        return (
          <Link
            key={href}
            href={href}
            {...(onNavigate ? { onClick: onNavigate } : {})}
            aria-current={current ? "page" : undefined}
            className={`group flex h-9 items-center gap-3 rounded-sm px-3 text-[13px] font-medium transition-colors ${
              current
                ? "bg-env-indigo text-env-cream"
                : "text-env-cream-mid hover:bg-env-cream-faint hover:text-env-cream"
            }`}
          >
            <Icon
              size={16}
              strokeWidth={1.75}
              aria-hidden="true"
              className={`shrink-0 transition-colors ${
                current ? "text-env-cream" : "text-env-cream-dim group-hover:text-env-cream-mid"
              }`}
            />
            {label}
          </Link>
        );
      })}
    </nav>
  );
}
