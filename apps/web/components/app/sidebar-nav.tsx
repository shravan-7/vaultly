"use client";

import { usePathname } from "next/navigation";
import { useNavCounts } from "@/hooks/use-nav-counts";
import { useSession } from "@/lib/auth";
import { useCurrentWorkspace } from "@/lib/workspace/hooks";
import { useCan } from "@/lib/workspace/permissions";
import {
  ALL_SECRETS,
  AREAS,
  HOME,
  MANAGE,
  VAULTS,
  isCurrentPath,
  showNavEntry,
  type NavEntry,
} from "./nav-entries";
import { NavRow } from "./nav-row";
import { SidebarVaults } from "./sidebar-vaults";

/**
 * SidebarNav - where to go
 *
 * Home, every secret, two areas whose pages are tabs (Sharing and Review),
 * and the vaults by name. What's set up now and then waits at the foot. A
 * count says something is waiting there. The narrow rail has the icons only,
 * and one for all vaults.
 */
export function SidebarNav({
  onNavigate,
  collapsed = false,
}: {
  onNavigate?: () => void;
  collapsed?: boolean;
}) {
  const pathname = usePathname();
  const { user } = useSession();
  const { current } = useCurrentWorkspace();
  const allowed = useCan();
  const counts = useNavCounts();
  const shown = (entry: NavEntry) => showNavEntry(entry, allowed, user?.isInstanceAdmin === true);
  const row = { collapsed, onNavigate };
  const entry = (e: NavEntry) => (
    <NavRow key={e.href} {...e} {...row} current={isCurrentPath(pathname, e.href)} />
  );

  return (
    <nav className="flex flex-1 flex-col gap-3.5" aria-label="Main">
      <div className="flex flex-col gap-0.5">
        {[HOME, ALL_SECRETS].map(entry)}
        {collapsed && entry(VAULTS)}
        {AREAS.map((area) => {
          const pages = area.entries.filter(shown);
          const first = pages[0];
          if (!first) return null;
          return (
            <NavRow
              key={area.label}
              {...row}
              href={first.href}
              label={area.label}
              icon={area.icon}
              current={pages.some((e) => isCurrentPath(pathname, e.href))}
              count={pages.reduce((sum, e) => sum + (counts[e.href] ?? 0), 0)}
              what={area.label === "Review" ? "expiring" : "pending"}
            />
          );
        })}
      </div>
      {!collapsed && current && <SidebarVaults onNavigate={onNavigate} />}
      <div className="mt-auto flex flex-col gap-0.5 pt-3">{MANAGE.filter(shown).map(entry)}</div>
    </nav>
  );
}
