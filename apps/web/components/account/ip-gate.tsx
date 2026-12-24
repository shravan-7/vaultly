"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { Network } from "lucide-react";
import { buttonStyles } from "@/components/app/styles";
import { useCurrentWorkspace } from "@/lib/workspace/hooks";

/** Pages that don't need the workspace: your account, and switching. */
const OPEN_PATHS = [
  "/settings/profile",
  "/settings/security",
  "/settings/notifications",
  "/workspaces",
  "/device",
  "/admin",
];

/**
 * IpGate - the workspace can't be used from this network (Slice 12.3)
 *
 * In place of the page, when the workspace's IP allowlist leaves out the
 * address you're at. The API enforces it (403 ip_not_allowed).
 */
export function IpGate({ children }: { children: React.ReactNode }) {
  const { current, refetch, isFetching } = useCurrentWorkspace();
  const pathname = usePathname();
  const open = OPEN_PATHS.some((path) => pathname === path || pathname.startsWith(`${path}/`));
  if (current?.ipAllowed !== false || open) return <>{children}</>;

  return (
    <section
      aria-labelledby="ip-gate-title"
      className="border-border bg-card mx-auto mt-10 max-w-md rounded-xl border px-6 py-8 text-center"
    >
      <Network size={28} strokeWidth={1.5} className="text-sage mx-auto" aria-hidden="true" />
      <h1 id="ip-gate-title" className="text-foreground mt-4 text-[18px] font-semibold">
        Not available from this network
      </h1>
      <p className="text-muted-foreground mt-2 text-[13.5px]">
        <span className="text-foreground font-medium">{current.name}</span> can only be used from
        certain IP addresses, and yours isn’t one of them. Connect to your team’s network or VPN and
        try again.
      </p>
      <div className="mt-6 flex flex-wrap justify-center gap-3">
        <button
          type="button"
          className={buttonStyles.primary}
          disabled={isFetching}
          onClick={() => void refetch()}
        >
          Try again
        </button>
        <Link href="/workspaces" className={buttonStyles.ghost}>
          Switch workspace
        </Link>
      </div>
    </section>
  );
}
