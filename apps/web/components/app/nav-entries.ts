import {
  CalendarClock,
  HeartPulse,
  Inbox,
  KeyRound,
  LayoutDashboard,
  Link2,
  ScrollText,
  Settings,
  ShieldCheck,
  Trash2,
  UserCheck,
  Vault,
} from "lucide-react";
import type { LucideIcon } from "lucide-react";
import type { Permission } from "@/lib/workspace/permissions";

/** One of the app's primary destinations. */
export interface NavEntry {
  href: string;
  label: string;
  icon: LucideIcon;
  /** Shown only to roles with this permission (ADR-042). */
  permission?: Permission;
  /** Shown only to instance admins (Slice 9.3); not a workspace role. */
  instanceAdmin?: boolean;
}

/** The destinations, grouped by what someone comes to do. */
export const NAV_GROUPS: { label: string | null; entries: NavEntry[] }[] = [
  {
    label: null,
    entries: [
      { href: "/dashboard", label: "Dashboard", icon: LayoutDashboard },
      { href: "/secrets", label: "Secrets", icon: KeyRound },
      { href: "/vaults", label: "Vaults", icon: Vault },
    ],
  },
  {
    label: "Sharing and access",
    entries: [
      { href: "/share-links", label: "Share links", icon: Link2, permission: "share_secrets" },
      { href: "/access", label: "Access", icon: UserCheck },
      { href: "/access-requests", label: "Access requests", icon: Inbox },
    ],
  },
  {
    label: "Review",
    entries: [
      { href: "/vaults/expiring", label: "Expiring", icon: CalendarClock },
      { href: "/secret-health", label: "Health", icon: HeartPulse, permission: "reveal_secrets" },
      { href: "/audit-log", label: "Audit log", icon: ScrollText, permission: "view_audit" },
      { href: "/trash", label: "Trash", icon: Trash2, permission: "trash_secrets" },
    ],
  },
  {
    label: "Manage",
    entries: [
      { href: "/settings", label: "Settings", icon: Settings },
      { href: "/admin", label: "Instance admin", icon: ShieldCheck, instanceAdmin: true },
    ],
  },
];

export const NAV_ENTRIES: NavEntry[] = NAV_GROUPS.flatMap((g) => g.entries);

/** Whether entry is shown, given the caller's workspace permissions and account. */
export const showNavEntry = (
  entry: NavEntry,
  allowed: (p: Permission) => boolean,
  isInstanceAdmin: boolean,
) => (!entry.permission || allowed(entry.permission)) && (!entry.instanceAdmin || isInstanceAdmin);

const isUnder = (pathname: string, href: string) =>
  pathname === href || pathname.startsWith(`${href}/`);

/** Whether a page belongs to a destination, and to no closer one: Expiring isn't Vaults. */
export const isCurrentPath = (pathname: string, href: string) =>
  isUnder(pathname, href) &&
  !NAV_ENTRIES.some((e) => e.href.length > href.length && isUnder(pathname, e.href));
