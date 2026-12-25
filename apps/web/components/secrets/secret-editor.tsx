"use client";

import { useEffect } from "react";
import { LoadError } from "@/components/app";
import { RequirePermission } from "@/components/app/require-permission";
import { WorkspaceGate } from "@/components/app/workspace-gate";
import { VaultLoader } from "@/components/vaults/vault-loader";
import { useRevealSecret } from "@/lib/secrets/hooks";
import type { Vault } from "@/types";
import { SecretForm } from "./secret-form";
import { Loading } from "@/components/app/loading";

const EDITORS = "members, admins and the owner";

/** New-secret page body, for roles that may create secrets (ADR-042). */
export function NewSecret({ vaultId }: { vaultId: string }) {
  return (
    <RequirePermission permission="edit_secrets" what="Creating secrets" who={EDITORS}>
      <VaultLoader vaultId={vaultId}>{(vault) => <SecretForm vault={vault} />}</VaultLoader>
    </RequirePermission>
  );
}

/** The same without a vault: the form asks for one. */
export function NewSecretAnywhere() {
  return (
    <RequirePermission permission="edit_secrets" what="Creating secrets" who={EDITORS}>
      <WorkspaceGate>{(workspace) => <SecretForm key={workspace.id} />}</WorkspaceGate>
    </RequirePermission>
  );
}

/**
 * Edit page body. Editing needs the current values, so it reveals the secret
 * once on open; the values live only in this page's state.
 */
export function EditSecret({ vaultId, secretId }: { vaultId: string; secretId: string }) {
  return (
    <RequirePermission permission="edit_secrets" what="Editing secrets" who={EDITORS}>
      <VaultLoader vaultId={vaultId}>
        {(vault) => <EditLoaded vault={vault} secretId={secretId} />}
      </VaultLoader>
    </RequirePermission>
  );
}

function EditLoaded({ vault, secretId }: { vault: Vault; secretId: string }) {
  const reveal = useRevealSecret(vault.id, secretId);
  const { mutate } = reveal;
  useEffect(() => mutate(), [mutate]);

  if (reveal.isError) return <LoadError what="this secret" onRetry={() => reveal.mutate()} />;
  if (!reveal.data) {
    return <Loading className="bg-muted mx-auto h-64 max-w-3xl rounded-sm" />;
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
