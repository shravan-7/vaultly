"use client";

import { useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { ArrowLeft, KeyRound, Pencil, Trash2 } from "lucide-react";
import {
  ConfirmDialog,
  EmptyState,
  LoadError,
  PageHeader,
  buttonStyles,
  toast,
} from "@/components/app";
import { WorkspaceGate } from "@/components/app/workspace-gate";
import { getErrorCode } from "@/lib/api-errors";
import { formatDate } from "@/lib/format";
import { useDeleteVault, useVault } from "@/lib/vaults/hooks";
import type { Vault } from "@/types";
import { VaultFormDialog } from "./vault-form-dialog";
import { VaultSwatch } from "./vault-swatch";

/**
 * VaultDetail - one vault: its identity, its actions, and (from Slice 1.4)
 * its secrets.
 */
export function VaultDetail({
  vaultId,
  children,
}: {
  vaultId: string;
  /** The vault's contents; defaults to the empty-secrets state. */
  children?: (vault: Vault) => React.ReactNode;
}) {
  return (
    <div className="mx-auto max-w-5xl">
      <Link
        href="/vaults"
        className="env-no-theme text-env-cream-mid hover:text-env-cream mb-6 inline-flex items-center gap-1.5 text-[13px] transition-colors"
      >
        <ArrowLeft size={14} strokeWidth={1.75} aria-hidden="true" />
        Vaults
      </Link>
      <WorkspaceGate>{() => <VaultBody vaultId={vaultId} contents={children} />}</WorkspaceGate>
    </div>
  );
}

function VaultBody({
  vaultId,
  contents,
}: {
  vaultId: string;
  contents?: ((vault: Vault) => React.ReactNode) | undefined;
}) {
  const router = useRouter();
  const { data: vault, isPending, isError, error, refetch } = useVault(vaultId);
  const remove = useDeleteVault();
  const [editing, setEditing] = useState(false);
  const [deleting, setDeleting] = useState(false);

  if (isPending) {
    return <div className="bg-env-cream-faint h-28 animate-pulse rounded-sm" aria-busy="true" />;
  }
  if (isError) {
    if (getErrorCode(error) === "not_found") {
      return (
        <EmptyState
          icon={KeyRound}
          title="Vault not found"
          description="It may have been deleted, or it belongs to another workspace."
          action={
            <Link href="/vaults" className={`${buttonStyles.outline} env-no-theme`}>
              Back to vaults
            </Link>
          }
        />
      );
    }
    return <LoadError what="this vault" onRetry={() => void refetch()} />;
  }

  const onDelete = async () => {
    await remove.mutateAsync(vault.id);
    toast.success("Vault deleted", `${vault.name} and its secrets are gone.`);
    router.push("/vaults");
  };

  return (
    <>
      <PageHeader
        title={vault.name}
        description={vault.description || undefined}
        actions={
          <>
            <button type="button" className={buttonStyles.outline} onClick={() => setEditing(true)}>
              <Pencil size={14} strokeWidth={1.75} aria-hidden="true" />
              Edit
            </button>
            <button type="button" className={buttonStyles.ghost} onClick={() => setDeleting(true)}>
              <Trash2 size={14} strokeWidth={1.75} aria-hidden="true" />
              Delete
            </button>
          </>
        }
      />
      <dl className="env-num text-env-cream-mid mt-4 flex flex-wrap items-center gap-x-6 gap-y-2 text-[12px]">
        <div className="flex items-center gap-2">
          <dt className="sr-only">Color</dt>
          <VaultSwatch color={vault.color} />
          <dd>{vault.color}</dd>
        </div>
        <div className="flex gap-1.5">
          <dt>secrets</dt>
          <dd className="text-env-cream-strong tabular-nums">{vault.secretCount}</dd>
        </div>
        <div className="flex gap-1.5">
          <dt>created</dt>
          <dd className="text-env-cream-strong">{formatDate(vault.createdAt)}</dd>
        </div>
      </dl>

      <div className="mt-8">
        {contents ? (
          contents(vault)
        ) : (
          <EmptyState
            icon={KeyRound}
            title="No secrets yet"
            description="Secrets you store in this vault will be listed here, encrypted at rest."
          />
        )}
      </div>

      <VaultFormDialog open={editing} onOpenChange={setEditing} vault={vault} />
      <ConfirmDialog
        open={deleting}
        onOpenChange={setDeleting}
        title={`Delete ${vault.name}?`}
        description={`Its ${vault.secretCount} ${vault.secretCount === 1 ? "secret goes" : "secrets go"} with it.`}
        confirmLabel="Delete vault"
        confirmText={vault.name}
        onConfirm={onDelete}
      />
    </>
  );
}
