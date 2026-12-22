"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { ScrollText, Server, ShieldCheck, ShieldOff, Users } from "lucide-react";
import { EmptyState, LoadError, buttonStyles } from "@/components/app";
import { useSession } from "@/lib/auth";
import { getErrorCode } from "@/lib/api-errors";

/**
 * The admin area's frame (Slice 9.3, API ADR-071): its sections, and the
 * page for anyone who isn't an instance admin. The API refuses them
 * either way; this covers a typed or bookmarked URL.
 */

const SECTIONS = [
  { href: "/admin", label: "Users", icon: Users },
  { href: "/admin/instance", label: "Instance", icon: Server },
  { href: "/admin/audit", label: "Audit log", icon: ScrollText },
];

export function AdminNav() {
  const pathname = usePathname();
  return (
    <nav
      aria-label="Admin sections"
      className="flex gap-1 overflow-x-auto pb-1 lg:flex-col lg:overflow-visible lg:pb-0"
    >
      {SECTIONS.map(({ href, label, icon: Icon }) => {
        const current = href === "/admin" ? pathname === href : pathname.startsWith(href);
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
              className={
                current ? "text-foreground" : "text-faint group-hover:text-muted-foreground"
              }
            />
            {label}
          </Link>
        );
      })}
    </nav>
  );
}

/** Children for an instance admin; an explanation for anyone else. */
export function AdminOnly({ children }: { children: React.ReactNode }) {
  const { user } = useSession();
  if (!user) return null;
  if (!user.isInstanceAdmin) {
    return (
      <EmptyState
        icon={ShieldOff}
        title="Instance admins only"
        description="The admin area manages this Vaultly instance's accounts. Ask one of its admins if you need something changed."
      />
    );
  }
  return <>{children}</>;
}

/** What a failed admin request shows: the way to two-factor, or a retry. */
export function AdminLoadError({
  error,
  what,
  onRetry,
}: {
  error: unknown;
  what: string;
  onRetry: () => void;
}) {
  if (getErrorCode(error) === "two_factor_required") {
    return (
      <EmptyState
        icon={ShieldCheck}
        title="Set up two-factor first"
        description="Instance admins can lock people out, so the admin area needs a second sign-in step on your account."
        action={
          <Link href="/settings/security" className={buttonStyles.primary}>
            Set up two-factor
          </Link>
        }
      />
    );
  }
  return <LoadError what={what} onRetry={onRetry} />;
}
