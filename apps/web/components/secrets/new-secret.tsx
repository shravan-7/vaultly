"use client";

import Link from "next/link";
import { Plus } from "lucide-react";
import { buttonStyles } from "@/components/app";
import { useSidebarVaults } from "@/lib/vaults/hooks";
import type { Vault } from "@/types";

/** "New secret": in this vault, or (without one) with the vault to choose in the form. */
export function NewSecret({
  vault,
  compact = false,
  wide = false,
  className = "",
}: {
  vault?: Pick<Vault, "id"> | undefined;
  /** The icon alone. */
  compact?: boolean;
  /** As wide as what it's in. */
  wide?: boolean;
  className?: string;
}) {
  const { data } = useSidebarVaults();
  const only = vault ?? (data?.total === 1 ? data.vaults[0] : undefined);
  if (!only && data?.vaults.length === 0) return null;
  return (
    <Link
      href={only ? `/vaults/${only.id}/secrets/new` : "/secrets/new"}
      className={`${buttonStyles.primary} ${compact ? "w-11 px-0!" : wide ? "w-full" : ""} ${className}`}
    >
      <Plus size={17} strokeWidth={2} aria-hidden="true" />
      <span className={compact ? "sr-only" : undefined}>New secret</span>
    </Link>
  );
}
