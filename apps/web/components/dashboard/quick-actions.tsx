"use client";

import { useState } from "react";
import { Inbox } from "lucide-react";
import { Modal, buttonStyles, fieldStyles, labelStyles } from "@/components/app";
import { NewSecret } from "@/components/secrets/new-secret";
import { AskSecretDialog } from "@/components/shares/ask-secret-dialog";
import { useShareLinksEnabled } from "@/lib/shares/hooks";
import { useAllVaults } from "@/lib/vaults/hooks";
import type { Vault } from "@/types";

/** Asking someone for a secret without going to a vault first; and on a small screen, adding one. */
export function QuickActions() {
  const linksOn = useShareLinksEnabled();
  const open = (useAllVaults().data ?? []).filter((v) => v.access !== "none");
  const [picking, setPicking] = useState(false);
  const [asking, setAsking] = useState<Vault | null>(null);
  if (open.length === 0) return null;
  // With one vault there's nothing to pick.
  const only = open.length === 1 ? open[0] : undefined;

  return (
    <div className="flex flex-wrap gap-2">
      {linksOn && (
        <button
          type="button"
          className={buttonStyles.outline}
          onClick={() => (only ? setAsking(only) : setPicking(true))}
        >
          <Inbox size={17} strokeWidth={1.75} aria-hidden="true" />
          Ask for a secret
        </button>
      )}
      <NewSecret className="lg:hidden" />
      {picking && (
        <PickVault
          vaults={open}
          onPick={(vault) => {
            setPicking(false);
            setAsking(vault);
          }}
          onClose={() => setPicking(false)}
        />
      )}
      {asking && <AskSecretDialog vault={asking} onClose={() => setAsking(null)} />}
    </div>
  );
}

function PickVault({
  vaults,
  onPick,
  onClose,
}: {
  vaults: Vault[];
  onPick: (vault: Vault) => void;
  onClose: () => void;
}) {
  const [id, setId] = useState(vaults[0]?.id ?? "");
  return (
    <Modal open onOpenChange={(open) => !open && onClose()} title="Where should it go?" width="sm">
      <form
        onSubmit={(event) => {
          event.preventDefault();
          const vault = vaults.find((v) => v.id === id);
          if (vault) onPick(vault);
        }}
      >
        <label htmlFor="pick-vault" className={labelStyles}>
          Vault
        </label>
        <select
          id="pick-vault"
          value={id}
          onChange={(e) => setId(e.target.value)}
          className={`${fieldStyles} mt-2`}
        >
          {vaults.map((v) => (
            <option key={v.id} value={v.id}>
              {v.name}
            </option>
          ))}
        </select>
        <div className="mt-6 flex justify-end gap-3">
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
