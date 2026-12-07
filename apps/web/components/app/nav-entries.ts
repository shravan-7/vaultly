import { Inbox, KeyRound, LayoutDashboard, Link2, ScrollText, Settings, Vault } from "lucide-react";
import type { LucideIcon } from "lucide-react";
import type { Permission } from "@/lib/workspace/permissions";

/**
 * The app's primary destinations, in workflow order: orient, open,
 * decide, verify, configure.
 */
export interface NavEntry {
  href: string;
  label: string;
  icon: LucideIcon;
  /** Shown only to roles with this permission (ADR-042). */
  permission?: Permission;
}

export const NAV_ENTRIES: NavEntry[] = [
  { href: "/dashboard", label: "Dashboard", icon: LayoutDashboard },
  { href: "/vaults", label: "Vaults", icon: Vault },
  { href: "/share-links", label: "Share links", icon: Link2, permission: "share_secrets" },
  { href: "/access", label: "Access", icon: KeyRound },
  { href: "/access-requests", label: "Access requests", icon: Inbox },
  { href: "/audit-log", label: "Audit log", icon: ScrollText, permission: "view_audit" },
  { href: "/settings", label: "Settings", icon: Settings },
];

export const isCurrentPath = (pathname: string, href: string) =>
  pathname === href || pathname.startsWith(`${href}/`);
