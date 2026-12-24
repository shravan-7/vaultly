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
import { NAV_GROUPS, isCurrentPath, showNavEntry } from "./nav-entries";

/**
 * SidebarNav - the primary destinations
 *
 * Icon + label rows, grouped by what someone comes to do. The current route
 * carries the sage wash, everything else stays quiet until hovered. Live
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
  const { isAuthenticated, user } = useSession();

  // Badges are workspace-scoped; until memberships resolve the header
  // that scopes them doesn't exist, so the count stays 0 (no badge).
  const { data: memberships } = useQuery({
    queryKey: WORKSPACES_QUERY_KEY,
    queryFn: () => workspaceService.list(),
    enabled: isAuthenticated,
  });
  const workspaceReady = (memberships?.data?.length ?? 0) > 0;
  const { count: pendingCount } = usePendingRequestsCount(workspaceReady);
  const allowed = useCan();
  const groups = NAV_GROUPS.map((group) => ({
    ...group,
    entries: group.entries.filter((e) => showNavEntry(e, allowed, user?.isInstanceAdmin === true)),
  })).filter((group) => group.entries.length > 0);

  return (
    <nav className="flex flex-col gap-4" aria-label="Main">
      {groups.map((group) => (
        <div key={group.label ?? "main"} className="flex flex-col gap-0.5">
          {group.label && !collapsed && (
            <p className="text-faint px-3 pb-1 text-[12px] font-medium">{group.label}</p>
          )}
          {group.entries.map(({ href, label, icon: Icon }) => {
            const current = isCurrentPath(pathname, href);
            const badge = href === "/access-requests" && pendingCount > 0 ? pendingCount : null;
            const accessibleName = badge ? `${label} ${badge} pending` : label;

            const linkProps = {
              href,
              ...(onNavigate ? { onClick: onNavigate } : {}),
              "aria-current": current ? ("page" as const) : undefined,
              "aria-label": collapsed && badge ? accessibleName : undefined,
              className: `group flex h-9 items-center gap-3 rounded-lg text-[13px] font-medium transition-colors ${
                collapsed ? "w-full justify-center px-0" : "px-3"
              } ${
                current
                  ? "bg-sage-wash text-sage"
                  : "text-muted-foreground hover:bg-muted hover:text-foreground"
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
                      current ? "text-sage" : "text-faint group-hover:text-muted-foreground"
                    }`}
                  />
                  {collapsed && badge ? (
                    <span
                      aria-hidden="true"
                      className="bg-sage-fill text-sage-ink absolute -top-1.5 -right-2.5 rounded-full px-1.5 font-mono text-[12px] leading-4 tabular-nums"
                    >
                      {badge}
                    </span>
                  ) : null}
                </span>
                {!collapsed && label}
                {!collapsed && badge ? (
                  <span
                    className={`ml-auto rounded-full px-1.5 font-mono text-[12px] leading-4 tabular-nums ${
                      current ? "bg-sage-fill text-sage-ink" : "bg-warning-wash text-warning"
                    }`}
                  >
                    {badge}
                    <span className="sr-only"> pending</span>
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
                    <Tooltip.Popup className="bg-panel border-border text-foreground shadow-card rounded-lg border px-2.5 py-1.5 text-[13px]">
                      {accessibleName}
                    </Tooltip.Popup>
                  </Tooltip.Positioner>
                </Tooltip.Portal>
              </Tooltip.Root>
            );
          })}
        </div>
      ))}
    </nav>
  );
}
