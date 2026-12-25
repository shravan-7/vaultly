import {
  CalendarClock,
  HeartPulse,
  House,
  Inbox,
  KeyRound,
  Link2,
  ScrollText,
  Server,
  Settings,
  ShieldCheck,
  Trash2,
  UserCheck,
  Users,
  Vault,
} from "lucide-react";
import type { LucideIcon } from "lucide-react";
import type { Permission } from "@/lib/workspace/permissions";

/** One of the app's destinations. */
export interface NavEntry {
  href: string;
  label: string;
  icon: LucideIcon;
  /** Another name people search for it by. */
  alias?: string;
  /** Shown only to roles with this permission (ADR-042). */
  permission?: Permission;
  /** Shown only to instance admins (Slice 9.3); not a workspace role. */
  instanceAdmin?: boolean;
}

/** Pages that belong together: one entry in the sidebar, and tabs over each page. */
export interface NavArea {
  label: string;
  icon: LucideIcon;
  entries: NavEntry[];
}

export const HOME: NavEntry = {
  href: "/dashboard",
  label: "Home",
  icon: House,
  alias: "Dashboard",
};
export const ALL_SECRETS: NavEntry = { href: "/secrets", label: "All secrets", icon: KeyRound };
export const VAULTS: NavEntry = { href: "/vaults", label: "Vaults", icon: Vault };

export const AREAS: NavArea[] = [
  {
    label: "Sharing",
    icon: Users,
    entries: [
      { href: "/share-links", label: "Share links", icon: Link2, permission: "share_secrets" },
      { href: "/access", label: "Access", icon: UserCheck },
      { href: "/access-requests", label: "Access requests", icon: Inbox },
    ],
  },
  {
    label: "Review",
    icon: ShieldCheck,
    entries: [
      { href: "/vaults/expiring", label: "Expiring", icon: CalendarClock },
      { href: "/secret-health", label: "Health", icon: HeartPulse, permission: "reveal_secrets" },
      { href: "/audit-log", label: "Audit log", icon: ScrollText, permission: "view_audit" },
      { href: "/trash", label: "Trash", icon: Trash2, permission: "trash_secrets" },
    ],
  },
];

export const MANAGE: NavEntry[] = [
  { href: "/settings", label: "Settings", icon: Settings },
  { href: "/admin", label: "Instance admin", icon: Server, instanceAdmin: true },
];

export const NAV_ENTRIES: NavEntry[] = [
  HOME,
  ALL_SECRETS,
  VAULTS,
  ...AREAS.flatMap((area) => area.entries),
  ...MANAGE,
];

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

/** The area a page is in, if it's in one. */
export const areaOf = (pathname: string) =>
  AREAS.find((area) => area.entries.some((e) => isCurrentPath(pathname, e.href)));
