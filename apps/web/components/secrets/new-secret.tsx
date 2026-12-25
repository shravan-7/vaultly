"use client";

import { useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Plus } from "lucide-react";
import { Modal, buttonStyles, fieldStyles, labelStyles } from "@/components/app";
import { confirmLeave } from "@/lib/leave-guard";
import { useAllVaults, useSidebarVaults } from "@/lib/vaults/hooks";
import type { Vault } from "@/types";

const newIn = (vaultId: string) => `/vaults/${vaultId}/secrets/new`;

/** "New secret": in this vault, or (without one) asking which vault first. */
export function NewSecret({
  vault,
  compact = false,
  wide = false,
  className = "",
}: {
  vault?: Vault | undefined;
  /** The icon alone. */
  compact?: boolean;
  /** As wide as what it's in. */
  wide?: boolean;
  className?: string;
}) {
  const [asking, setAsking] = useState(false);
  const { data } = useSidebarVaults();
  const only = vault ?? (data?.total === 1 ? data.vaults[0] : undefined);
  const look = `${buttonStyles.primary} ${compact ? "w-11 px-0!" : wide ? "w-full" : ""} ${className}`;
  const inside = (
    <>
      <Plus size={17} strokeWidth={2} aria-hidden="true" />
      <span className={compact ? "sr-only" : undefined}>New secret</span>
    </>
  );

  if (only) {
    return (
      <Link href={newIn(only.id)} className={look}>
        {inside}
      </Link>
    );
  }
  if (data && data.vaults.length === 0) return null;
  return (
    <>
      <button type="button" className={look} onClick={() => setAsking(true)}>
        {inside}
      </button>
      {asking && <WhichVault onClose={() => setAsking(false)} />}
    </>
  );
}

function WhichVault({ onClose }: { onClose: () => void }) {
  const router = useRouter();
  const [chosen, setChosen] = useState("");
  const vaults = (useAllVaults().data ?? []).filter((v) => v.access !== "none");
  return (
    <Modal
      open
      onOpenChange={(open) => !open && onClose()}
      title="New secret"
      description="Everyone who can open the vault can open the secret."
    >
      <form
        className="space-y-5"
        onSubmit={(event) => {
          event.preventDefault();
          if (!chosen) return;
          onClose();
          confirmLeave(() => router.push(newIn(chosen)));
        }}
      >
        <div>
          <label htmlFor="new-secret-vault" className={labelStyles}>
            Vault
          </label>
          <select
            id="new-secret-vault"
            required
            autoFocus
            value={chosen}
            onChange={(event) => setChosen(event.target.value)}
            className={`${fieldStyles} mt-2`}
          >
            <option value="" disabled>
              Choose a vault
            </option>
            {vaults.map((v) => (
              <option key={v.id} value={v.id}>
                {v.name}
              </option>
            ))}
          </select>
        </div>
        <div className="flex justify-end gap-3">
          <button type="button" className={buttonStyles.outline} onClick={onClose}>
            Cancel
          </button>
          <button type="submit" className={buttonStyles.primary}>
            Continue
          </button>
        </div>
      </form>
    </Modal>
  );
}
