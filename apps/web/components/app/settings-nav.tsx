"use client";

import { useEffect, useRef } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { Bell, Bot, Building2, ShieldCheck, User, Users, UsersRound, Webhook } from "lucide-react";
import { PageHeader } from "./page-header";
import { useCan, type Permission } from "@/lib/workspace/permissions";

interface SettingsSection {
  href: string;
  label: string;
  icon: typeof User;
  /** What the page is for, under its title. */
  description: string;
  needs?: Permission;
}

const YOURS: SettingsSection[] = [
  {
    href: "/settings/profile",
    label: "Profile",
    icon: User,
    description: "Your name, your email and how Vaultly looks.",
  },
  {
    href: "/settings/security",
    label: "Security",
    icon: ShieldCheck,
    description: "How you sign in, and where you're signed in.",
  },
  {
    href: "/settings/notifications",
    label: "Notifications",
    icon: Bell,
    description: "What Vaultly emails you about.",
  },
];

const WORKSPACE: SettingsSection[] = [
  {
    href: "/settings/workspace",
    label: "Workspace",
    icon: Building2,
    description: "Its name, where it can be used from, and who owns it.",
  },
  {
    href: "/settings/members",
    label: "Members",
    icon: Users,
    description: "Who belongs to this workspace, and what they may do.",
  },
  // ADR-090: owners and admins.
  {
    href: "/settings/groups",
    label: "Groups",
    icon: UsersRound,
    description: "Give vaults to a team instead of one person at a time.",
    needs: "manage_vault_access",
  },
  // Slice 8.1: owners and admins.
  {
    href: "/settings/service-accounts",
    label: "Service accounts",
    icon: Bot,
    description: "For scripts, CI jobs and servers that need secrets.",
    needs: "manage_members",
  },
  // Slice 10.2: owners and admins.
  {
    href: "/settings/webhooks",
    label: "Webhooks",
    icon: Webhook,
    description: "Tell a chat channel or your own systems what happens here.",
    needs: "manage_members",
  },
];

export const SETTINGS_SECTIONS = [...YOURS, ...WORKSPACE];

const isCurrent = (pathname: string, href: string) =>
  pathname === href || pathname.startsWith(`${href}/`);

/** The title of the section that's open, for the whole area. */
export function SettingsTitle() {
  const pathname = usePathname();
  const section = SETTINGS_SECTIONS.find((s) => isCurrent(pathname, s.href));
  return <PageHeader title={section?.label ?? "Settings"} description={section?.description} />;
}

/**
 * SettingsNav - the settings sections
 *
 * What's about the person, then what's about the workspace. A section a role
 * can't use isn't listed (its page still refuses). A quiet vertical list on
 * desktop; on small screens a strip that scrolls sideways, to the open section.
 */
export function SettingsNav() {
  const pathname = usePathname();
  const can = useCan();
  const open = useRef<HTMLAnchorElement>(null);
  useEffect(() => {
    // Only sideways: the page itself stays where it is.
    const link = open.current;
    const strip = link?.closest("nav");
    if (link && strip) strip.scrollLeft = link.offsetLeft - strip.offsetLeft - 24;
  }, [pathname]);

  return (
    <nav
      aria-label="Settings sections"
      className="-mx-4 flex [scrollbar-width:none] gap-1 overflow-x-auto px-4 pb-1 sm:mx-0 sm:px-0 lg:flex-col lg:gap-5 lg:overflow-visible lg:pb-0"
    >
      {[
        { label: "Your account", sections: YOURS },
        { label: "This workspace", sections: WORKSPACE.filter((s) => !s.needs || can(s.needs)) },
      ].map((group) => (
        <div key={group.label} className="flex gap-1 lg:flex-col lg:gap-0.5">
          <p className="text-faint hidden px-3 pb-1 text-[12px] font-medium lg:block">
            {group.label}
          </p>
          {group.sections.map(({ href, label, icon: Icon }) => {
            const current = isCurrent(pathname, href);
            return (
              <Link
                key={href}
                ref={current ? open : undefined}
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
          })}
        </div>
      ))}
    </nav>
  );
}
