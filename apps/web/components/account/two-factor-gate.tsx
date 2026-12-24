"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { ShieldCheck } from "lucide-react";
import { buttonStyles } from "@/components/app/styles";
import { useMe } from "@/lib/account/hooks";
import { useCurrentWorkspace } from "@/lib/workspace/hooks";

/** Pages an owner or admin without two-factor can still use: their account, and switching. */
const OPEN_PATHS = ["/settings/profile", "/settings/security", "/workspaces"];

/**
 * TwoFactorGate - owners and admins must use two-factor (Slice 4.5)
 *
 * In a workspace where you're the owner or an admin, without a second
 * factor you see this instead of the page: set it up, or switch to another
 * workspace. Your account settings stay open. Members and viewers never
 * see it. The API enforces the same rule (403 two_factor_required).
 */
export function TwoFactorGate({ children }: { children: React.ReactNode }) {
  const { data: me } = useMe();
  const { current } = useCurrentWorkspace();
  const pathname = usePathname();
  const gated =
    me?.twoFactorEnabled === false &&
    (current?.role === "owner" || current?.role === "admin") &&
    !OPEN_PATHS.some((path) => pathname === path || pathname.startsWith(`${path}/`));
  if (!gated || !current) return <>{children}</>;

  const as = current.role === "owner" ? "the owner" : "an admin";
  return (
    <section
      aria-labelledby="two-factor-gate-title"
      className="border-border bg-card mx-auto mt-10 max-w-md rounded-xl border px-6 py-8 text-center"
    >
      <ShieldCheck size={28} strokeWidth={1.5} className="text-sage mx-auto" aria-hidden="true" />
      <h1 id="two-factor-gate-title" className="text-foreground mt-4 text-[18px] font-semibold">
        Turn on two-factor authentication
      </h1>
      <p className="text-muted-foreground mt-2 text-[13.5px]">
        As {as} of <span className="text-foreground font-medium">{current.name}</span>, you must
        turn on two-factor authentication to continue.
      </p>
      <div className="mt-6 flex flex-wrap justify-center gap-3">
        <Link href="/settings/security" className={`${buttonStyles.primary}`}>
          Set up now
        </Link>
        <Link href="/workspaces" className={`${buttonStyles.ghost}`}>
          Switch workspace
        </Link>
      </div>
    </section>
  );
}
