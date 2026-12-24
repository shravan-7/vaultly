import {
  HeartPulse,
  Inbox,
  KeyRound,
  LayoutDashboard,
  Link2,
  ScrollText,
  Settings,
  ShieldCheck,
  Trash2,
  Vault,
} from "lucide-react";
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
  /** Shown only to instance admins (Slice 9.3); not a workspace role. */
  instanceAdmin?: boolean;
}

export const NAV_ENTRIES: NavEntry[] = [
  { href: "/dashboard", label: "Dashboard", icon: LayoutDashboard },
  { href: "/vaults", label: "Vaults", icon: Vault },
  { href: "/share-links", label: "Share links", icon: Link2, permission: "share_secrets" },
  { href: "/access", label: "Access", icon: KeyRound },
  { href: "/access-requests", label: "Access requests", icon: Inbox },
  { href: "/audit-log", label: "Audit log", icon: ScrollText, permission: "view_audit" },
  { href: "/secret-health", label: "Health", icon: HeartPulse, permission: "reveal_secrets" },
  { href: "/trash", label: "Trash", icon: Trash2, permission: "trash_secrets" },
  { href: "/settings", label: "Settings", icon: Settings },
  { href: "/admin", label: "Instance admin", icon: ShieldCheck, instanceAdmin: true },
];

/** Whether entry is shown, given the caller's workspace permissions and account. */
export const showNavEntry = (
  entry: NavEntry,
  allowed: (p: Permission) => boolean,
  isInstanceAdmin: boolean,
) => (!entry.permission || allowed(entry.permission)) && (!entry.instanceAdmin || isInstanceAdmin);

export const isCurrentPath = (pathname: string, href: string) =>
  pathname === href || pathname.startsWith(`${href}/`);
