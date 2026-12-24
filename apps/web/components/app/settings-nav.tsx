"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { Bell, Bot, Building2, ShieldCheck, User, Users, UsersRound, Webhook } from "lucide-react";
import { useCan, type Permission } from "@/lib/workspace/permissions";

/**
 * SettingsNav - the settings sections
 *
 * Account on top, tenancy below: profile, security and notifications are
 * about the person; workspace, members, groups, service accounts and webhooks are about the org. A
 * section a role can't use isn't listed (its page still refuses). A quiet
 * vertical list on desktop, a horizontally scrolling strip on small
 * screens. The active section washes lighter than the sidebar's seal —
 * secondary navigation, second loudness.
 */

export const SETTINGS_SECTIONS: {
  href: string;
  label: string;
  icon: typeof User;
  needs?: Permission;
}[] = [
  { href: "/settings/profile", label: "Profile", icon: User },
  { href: "/settings/security", label: "Security", icon: ShieldCheck },
  { href: "/settings/notifications", label: "Notifications", icon: Bell },
  { href: "/settings/workspace", label: "Workspace", icon: Building2 },
  { href: "/settings/members", label: "Members", icon: Users },
  // ADR-090: owners and admins.
  { href: "/settings/groups", label: "Groups", icon: UsersRound, needs: "manage_vault_access" },
  // Slice 8.1: owners and admins.
  {
    href: "/settings/service-accounts",
    label: "Service accounts",
    icon: Bot,
    needs: "manage_members",
  },
  // Slice 10.2: owners and admins.
  { href: "/settings/webhooks", label: "Webhooks", icon: Webhook, needs: "manage_members" },
];

export function SettingsNav() {
  const pathname = usePathname();
  const can = useCan();

  return (
    <nav
      aria-label="Settings sections"
      className="flex gap-1 overflow-x-auto pb-1 lg:flex-col lg:overflow-visible lg:pb-0"
    >
      {SETTINGS_SECTIONS.filter((s) => !s.needs || can(s.needs)).map(
        ({ href, label, icon: Icon }) => {
          const current = pathname === href || pathname.startsWith(`${href}/`);
          return (
            <Link
              key={href}
              href={href}
              aria-current={current ? "page" : undefined}
              className={`group flex h-9 shrink-0 items-center gap-2.5 rounded-sm px-3 text-[13px] font-medium whitespace-nowrap transition-colors ${
                current
                  ? "bg-muted text-foreground"
                  : "text-muted-foreground hover:bg-muted hover:text-foreground"
              }`}
            >
              <Icon
                size={15}
                strokeWidth={1.75}
                aria-hidden="true"
                className={`shrink-0 transition-colors ${
                  current ? "text-foreground" : "text-faint group-hover:text-muted-foreground"
                }`}
              />
              {label}
            </Link>
          );
        },
      )}
    </nav>
  );
}
