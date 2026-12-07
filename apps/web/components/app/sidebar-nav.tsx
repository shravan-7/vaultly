"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useQuery } from "@tanstack/react-query";
import { Tooltip } from "@base-ui/react/tooltip";
import { useSession } from "@/lib/auth";
import { WORKSPACES_QUERY_KEY } from "@/lib/workspace/resolve";
import { workspaceService } from "@/services/workspaces";
import { usePendingRequestsCount } from "@/hooks/use-pending-requests-count";
import { useCan } from "@/lib/workspace/permissions";
import { NAV_ENTRIES, isCurrentPath } from "./nav-entries";

/**
 * SidebarNav - the primary destinations
 *
 * Icon + label rows at product register: the current route carries the
 * seal (indigo fill), everything else stays quiet until hovered. Live
 * counts surface where they exist — today the pending access-request
 * count for the effective workspace, as a mono chip (a dot on the
 * collapsed rail). When the rail is collapsed the labels move into
 * tooltips on the right.
 */
export function SidebarNav({
  onNavigate,
  collapsed = false,
}: {
  onNavigate?: () => void;
  collapsed?: boolean;
}) {
  const pathname = usePathname();
  const { isAuthenticated } = useSession();

  // Badges are workspace-scoped; until memberships resolve the header
  // that scopes them doesn't exist, so the count stays 0 (no badge).
  const { data: memberships } = useQuery({
    queryKey: WORKSPACES_QUERY_KEY,
    queryFn: () => workspaceService.list(),
    enabled: isAuthenticated,
  });
  const workspaceReady = (memberships?.data?.length ?? 0) > 0;
  const pendingCount = usePendingRequestsCount(workspaceReady);
  const allowed = useCan();

  return (
    <nav className="flex flex-col gap-1" aria-label="Main">
      {NAV_ENTRIES.filter((e) => !e.permission || allowed(e.permission)).map(
        ({ href, label, icon: Icon }) => {
          const current = isCurrentPath(pathname, href);
          const badge = href === "/access-requests" && pendingCount > 0 ? pendingCount : null;
          const accessibleName = badge ? `${label}, ${badge} pending` : label;

          const linkProps = {
            href,
            ...(onNavigate ? { onClick: onNavigate } : {}),
            "aria-current": current ? ("page" as const) : undefined,
            "aria-label": badge ? accessibleName : undefined,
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
              <span className="relative shrink-0">
                <Icon
                  size={16}
                  strokeWidth={1.75}
                  aria-hidden="true"
                  className={`transition-colors ${
                    current ? "text-env-cream" : "text-env-cream-dim group-hover:text-env-cream-mid"
                  }`}
                />
                {collapsed && badge ? (
                  <span
                    aria-hidden="true"
                    className="bg-env-indigo-bright absolute -top-1 -right-1.5 size-1.5 rounded-full"
                  />
                ) : null}
              </span>
              {!collapsed && label}
              {!collapsed && badge ? (
                <span
                  className={`env-num ml-auto rounded-sm px-1.5 text-[10px] leading-4 ${
                    current
                      ? "bg-env-ink/25 text-env-cream"
                      : "bg-env-cream-faint text-env-cream-strong"
                  }`}
                >
                  {badge}
                </span>
              ) : null}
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
                    {accessibleName}
                  </Tooltip.Popup>
                </Tooltip.Positioner>
              </Tooltip.Portal>
            </Tooltip.Root>
          );
        },
      )}
    </nav>
  );
}
