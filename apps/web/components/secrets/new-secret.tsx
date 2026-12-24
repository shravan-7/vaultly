"use client";

import { useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Plus } from "lucide-react";
import { Modal, buttonStyles, fieldStyles, labelStyles } from "@/components/app";
import { useAllVaults } from "@/lib/vaults/hooks";
import type { Vault } from "@/types";

const icon = <Plus size={15} strokeWidth={2} aria-hidden="true" />;
const newIn = (vaultId: string) => `/vaults/${vaultId}/secrets/new`;

/** "New secret": in this vault, or (without one) asking which vault first. */
export function NewSecret({ vault }: { vault?: Vault | undefined }) {
  const router = useRouter();
  const [asking, setAsking] = useState(false);
  const [chosen, setChosen] = useState("");
  const { data } = useAllVaults();
  const vaults = (data ?? []).filter((v) => v.access !== "none");
  const only = vault ?? (vaults.length === 1 ? vaults[0] : undefined);

  if (only) {
    return (
      <Link href={newIn(only.id)} className={buttonStyles.primary}>
        {icon}
        New secret
      </Link>
    );
  }
  if (data && vaults.length === 0) return null;
  return (
    <>
      <button type="button" className={buttonStyles.primary} onClick={() => setAsking(true)}>
        {icon}
        New secret
      </button>
      <Modal
        open={asking}
        onOpenChange={setAsking}
        title="New secret"
        description="Everyone who can open the vault can open the secret."
      >
        <form
          className="space-y-5"
          onSubmit={(event) => {
            event.preventDefault();
            if (chosen) router.push(newIn(chosen));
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
            <button type="button" className={buttonStyles.ghost} onClick={() => setAsking(false)}>
              Cancel
            </button>
            <button type="submit" className={buttonStyles.primary}>
              Continue
            </button>
          </div>
        </form>
      </Modal>
    </>
  );
}
