"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { Tooltip } from "@base-ui/react/tooltip";
import { NAV_ENTRIES, isCurrentPath } from "./nav-entries";

/**
 * SidebarNav - the primary destinations
 *
 * Icon + label rows at product register: the current route carries the
 * seal (indigo fill), everything else stays quiet until hovered. When
 * the rail is collapsed the labels move into tooltips on the right.
 */
export function SidebarNav({
  onNavigate,
  collapsed = false,
}: {
  onNavigate?: () => void;
  collapsed?: boolean;
}) {
  const pathname = usePathname();

  return (
    <nav className="flex flex-col gap-1" aria-label="Main">
      {NAV_ENTRIES.map(({ href, label, icon: Icon }) => {
        const current = isCurrentPath(pathname, href);

        const linkProps = {
          href,
          ...(onNavigate ? { onClick: onNavigate } : {}),
          "aria-current": current ? ("page" as const) : undefined,
          className: `group flex h-9 items-center gap-3 rounded-sm text-[13px] font-medium transition-colors ${
            collapsed ? "w-full justify-center px-0" : "px-3"
          } ${
            current
              ? "bg-env-indigo text-env-cream"
              : "text-env-cream-mid hover:bg-env-cream-faint hover:text-env-cream"
          }`,
        };

        const content = (
          <>
            <Icon
              size={16}
              strokeWidth={1.75}
              aria-hidden="true"
              className={`shrink-0 transition-colors ${
                current ? "text-env-cream" : "text-env-cream-dim group-hover:text-env-cream-mid"
              }`}
            />
            {!collapsed && label}
          </>
        );

        if (!collapsed) {
          return (
            <Link key={href} {...linkProps}>
              {content}
            </Link>
          );
        }

        return (
          <Tooltip.Root key={href}>
            <Tooltip.Trigger render={<Link {...linkProps}>{content}</Link>} />
            <Tooltip.Portal>
              <Tooltip.Positioner side="right" sideOffset={8} className="z-50">
                <Tooltip.Popup className="bg-env-ink-2 border-env-line text-env-cream env-shadow-paper-soft rounded-sm border px-2.5 py-1.5 text-[12px]">
                  {label}
                </Tooltip.Popup>
              </Tooltip.Positioner>
            </Tooltip.Portal>
          </Tooltip.Root>
        );
      })}
    </nav>
  );
}
