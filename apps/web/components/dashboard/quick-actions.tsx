"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { Inbox, Plus } from "lucide-react";
import { Modal, buttonStyles, fieldStyles, labelStyles } from "@/components/app";
import { AskSecretDialog } from "@/components/shares/ask-secret-dialog";
import { useShareLinksEnabled } from "@/lib/shares/hooks";
import { useAllVaults } from "@/lib/vaults/hooks";
import type { Vault } from "@/types";

/** Adding a secret, or asking someone for one, without going to a vault first. */
export function QuickActions() {
  const router = useRouter();
  const linksOn = useShareLinksEnabled();
  const open = (useAllVaults().data ?? []).filter((v) => v.access !== "none");
  const [picking, setPicking] = useState<"new" | "ask" | null>(null);
  const [asking, setAsking] = useState<Vault | null>(null);
  if (open.length === 0) return null;

  const go = (what: "new" | "ask", vault: Vault) => {
    setPicking(null);
    if (what === "new") router.push(`/vaults/${vault.id}/secrets/new`);
    else setAsking(vault);
  };
  // With one vault there's nothing to pick.
  const start = (what: "new" | "ask") => {
    const only = open.length === 1 ? open[0] : undefined;
    if (only) go(what, only);
    else setPicking(what);
  };

  return (
    <>
      <button type="button" className={buttonStyles.primary} onClick={() => start("new")}>
        <Plus size={15} strokeWidth={2} aria-hidden="true" />
        New secret
      </button>
      {linksOn && (
        <button type="button" className={buttonStyles.outline} onClick={() => start("ask")}>
          <Inbox size={15} strokeWidth={1.75} aria-hidden="true" />
          Ask for one
        </button>
      )}
      {picking && (
        <PickVault
          vaults={open}
          title={picking === "new" ? "Which vault is it for?" : "Where should it go?"}
          onPick={(vault) => go(picking, vault)}
          onClose={() => setPicking(null)}
        />
      )}
      {asking && <AskSecretDialog vault={asking} onClose={() => setAsking(null)} />}
    </>
  );
}

function PickVault({
  vaults,
  title,
  onPick,
  onClose,
}: {
  vaults: Vault[];
  title: string;
  onPick: (vault: Vault) => void;
  onClose: () => void;
}) {
  const [id, setId] = useState(vaults[0]?.id ?? "");
  return (
    <Modal open onOpenChange={(open) => !open && onClose()} title={title} width="sm">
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
