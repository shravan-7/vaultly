"use client";

import { useEffect } from "react";
import { LoadError } from "@/components/app";
import { VaultLoader } from "@/components/vaults/vault-loader";
import { useRevealSecret } from "@/lib/secrets/hooks";
import type { Vault } from "@/types";
import { SecretForm } from "./secret-form";

/** New-secret page body. */
export function NewSecret({ vaultId }: { vaultId: string }) {
  return <VaultLoader vaultId={vaultId}>{(vault) => <SecretForm vault={vault} />}</VaultLoader>;
}

/**
 * Edit page body. Editing needs the current values, so it reveals the secret
 * once on open; the values live only in this page's state.
 */
export function EditSecret({ vaultId, secretId }: { vaultId: string; secretId: string }) {
  return (
    <VaultLoader vaultId={vaultId}>
      {(vault) => <EditLoaded vault={vault} secretId={secretId} />}
    </VaultLoader>
  );
}

function EditLoaded({ vault, secretId }: { vault: Vault; secretId: string }) {
  const reveal = useRevealSecret(vault.id, secretId);
  const { mutate } = reveal;
  useEffect(() => mutate(), [mutate]);

  if (reveal.isError) return <LoadError what="this secret" onRetry={() => reveal.mutate()} />;
  if (!reveal.data) {
    return (
      <div
        className="bg-env-cream-faint mx-auto h-64 max-w-3xl animate-pulse rounded-sm"
        aria-busy="true"
      />
    );
  }
  if (reveal.data.status === "trashed") {
    return (
      <LoadError
        what="this secret: it's in the trash. Restore it first"
        onRetry={() => reveal.mutate()}
      />
    );
  }
  return <SecretForm vault={vault} secret={reveal.data} />;
}
