"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { Building2, CreditCard, ShieldCheck, User, Users } from "lucide-react";

/**
 * SettingsNav - the settings sections
 *
 * Account on top, tenancy below: profile and security are about the
 * person; workspace, members, and billing are about the org. A quiet
 * vertical list on desktop, a horizontally scrolling strip on small
 * screens. The active section washes lighter than the sidebar's seal —
 * secondary navigation, second loudness.
 */

const SECTIONS = [
  { href: "/settings/profile", label: "Profile", icon: User },
  { href: "/settings/security", label: "Security", icon: ShieldCheck },
  { href: "/settings/workspace", label: "Workspace", icon: Building2 },
  { href: "/settings/members", label: "Members", icon: Users },
  { href: "/settings/billing", label: "Billing", icon: CreditCard },
];

export function SettingsNav() {
  const pathname = usePathname();

  return (
    <nav
      aria-label="Settings sections"
      className="flex gap-1 overflow-x-auto pb-1 lg:flex-col lg:overflow-visible lg:pb-0"
    >
      {SECTIONS.map(({ href, label, icon: Icon }) => {
        const current = pathname === href;
        return (
          <Link
            key={href}
            href={href}
            aria-current={current ? "page" : undefined}
            className={`group flex h-9 shrink-0 items-center gap-2.5 rounded-sm px-3 text-[13px] font-medium whitespace-nowrap transition-colors ${
              current
                ? "bg-env-cream-faint text-env-cream"
                : "text-env-cream-mid hover:bg-env-cream-faint hover:text-env-cream"
            }`}
          >
            <Icon
              size={15}
              strokeWidth={1.75}
              aria-hidden="true"
              className={`shrink-0 transition-colors ${
                current ? "text-env-cream" : "text-env-cream-dim group-hover:text-env-cream-mid"
              }`}
            />
            {label}
          </Link>
        );
      })}
    </nav>
  );
}
