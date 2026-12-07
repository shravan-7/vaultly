"use client";

import type { ReactNode } from "react";
import { can, type Permission } from "@/lib/workspace/permissions";
import { useCurrentWorkspace } from "@/lib/workspace/hooks";
import { NoPermission } from "./no-permission";

/**
 * RequirePermission - render a page body only for roles that may use it
 * (ADR-042). While the role loads it shows a placeholder, not a flash of
 * the refusal; without the permission it shows NoPermission, and the body
 * (with any data it would fetch) never mounts.
 */
export function RequirePermission({
  permission,
  what,
  who,
  children,
}: {
  permission: Permission;
  what: string;
  who: string;
  children: ReactNode;
}) {
  const { current, isPending } = useCurrentWorkspace();
  if (isPending) {
    return (
      <div
        className="bg-env-cream-faint mx-auto h-64 max-w-3xl animate-pulse rounded-sm"
        aria-busy="true"
      />
    );
  }
  if (!can(current?.role, permission)) {
    return (
      <div className="mx-auto max-w-3xl">
        <NoPermission what={what} who={who} />
      </div>
    );
  }
  return <>{children}</>;
}
