import { Inbox, LayoutDashboard, Link2, ScrollText, Settings, Vault } from "lucide-react";
import type { LucideIcon } from "lucide-react";

/**
 * The app's primary destinations, in workflow order: orient, open,
 * decide, verify, configure.
 */
export interface NavEntry {
  href: string;
  label: string;
  icon: LucideIcon;
}

export const NAV_ENTRIES: NavEntry[] = [
  { href: "/dashboard", label: "Dashboard", icon: LayoutDashboard },
  { href: "/vaults", label: "Vaults", icon: Vault },
  { href: "/share-links", label: "Share links", icon: Link2 },
  { href: "/access-requests", label: "Access requests", icon: Inbox },
  { href: "/audit-log", label: "Audit log", icon: ScrollText },
  { href: "/settings", label: "Settings", icon: Settings },
];

export const isCurrentPath = (pathname: string, href: string) =>
  pathname === href || pathname.startsWith(`${href}/`);
