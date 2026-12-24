"use client";

import { useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { ArrowLeft, Download, Pencil, Trash2 } from "lucide-react";
import { ConfirmDialog, PageHeader, buttonStyles, toast } from "@/components/app";
import { SecretList } from "@/components/secrets/secret-list";
import { accessEnds, useNow } from "@/lib/access/expiry";
import { formatDate } from "@/lib/format";
import { useDocumentTitle } from "@/hooks/use-document-title";
import { useTrashDays } from "@/lib/instance";
import { useDeleteVault } from "@/lib/vaults/hooks";
import { useCan } from "@/lib/workspace/permissions";
import type { Vault } from "@/types";
import { ExportDialog } from "./export-dialog";
import { VaultAccessPanel } from "./vault-access";
import { VaultFormDialog } from "./vault-form-dialog";
import { VaultLoader } from "./vault-loader";
import { VaultSwatch } from "./vault-swatch";

/**
 * VaultDetail - one vault: its identity, its actions, and its secrets.
 */
export function VaultDetail({ vaultId }: { vaultId: string }) {
  return (
    <div className="mx-auto max-w-6xl">
      <Link
        href="/vaults"
        className="text-muted-foreground hover:text-foreground mb-6 inline-flex items-center gap-1.5 text-[13px] transition-colors"
      >
        <ArrowLeft size={14} strokeWidth={1.75} aria-hidden="true" />
        Vaults
      </Link>
      <VaultLoader vaultId={vaultId}>{(vault) => <VaultBody vault={vault} />}</VaultLoader>
    </div>
  );
}

function VaultBody({ vault }: { vault: Vault }) {
  useDocumentTitle(vault.name);
  const router = useRouter();
  const remove = useDeleteVault();
  const [editing, setEditing] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [exporting, setExporting] = useState(false);
  const allowed = useCan();
  const secretCount = vault.secretCount ?? 0;
  const now = useNow();
  const trashDays = useTrashDays();

  const onDelete = async () => {
    await remove.mutateAsync(vault.id);
    toast.success("Vault deleted", `${vault.name} and its secrets are in the trash.`);
    router.push("/vaults");
  };

  return (
    <>
      <PageHeader
        title={vault.name}
        description={vault.description || undefined}
        actions={
          (allowed("reveal_secrets") || allowed("manage_vaults")) && (
            <>
              {allowed("reveal_secrets") && (
                <button
                  type="button"
                  className={buttonStyles.outline}
                  onClick={() => setExporting(true)}
                  disabled={exporting}
                >
                  <Download size={14} strokeWidth={1.75} aria-hidden="true" />
                  {exporting ? "Exporting…" : "Export"}
                </button>
              )}
              {allowed("manage_vaults") && (
                <>
                  <button
                    type="button"
                    className={buttonStyles.outline}
                    onClick={() => setEditing(true)}
                  >
                    <Pencil size={14} strokeWidth={1.75} aria-hidden="true" />
                    Edit
                  </button>
                  <button
                    type="button"
                    className={buttonStyles.ghost}
                    onClick={() => setDeleting(true)}
                  >
                    <Trash2 size={14} strokeWidth={1.75} aria-hidden="true" />
                    Delete
                  </button>
                </>
              )}
            </>
          )
        }
      />
      <dl className="text-muted-foreground mt-4 flex flex-wrap items-center gap-x-6 gap-y-2 font-mono text-[13px] tabular-nums">
        <div className="flex items-center gap-2">
          <dt className="sr-only">Color</dt>
          <VaultSwatch color={vault.color} size="lg" />
        </div>
        <div className="flex gap-1.5">
          <dt>secrets</dt>
          <dd className="text-foreground tabular-nums">{secretCount}</dd>
        </div>
        {vault.access === "granted" && (
          <div className="flex gap-1.5">
            <dt>access</dt>
            <dd className="text-foreground">
              {vault.accessExpiresAt ? accessEnds(vault.accessExpiresAt, now) : "permanent"}
            </dd>
          </div>
        )}
        <div className="flex gap-1.5">
          <dt>created</dt>
          <dd className="text-foreground">{formatDate(vault.createdAt)}</dd>
        </div>
      </dl>

      <div className="mt-8">
        {/* Keyed: another vault starts with its own search and filter state. */}
        <SecretList key={vault.id} vault={vault} />
      </div>

      {allowed("manage_vault_access") && (
        <div className="mt-10">
          <VaultAccessPanel vault={vault} />
        </div>
      )}

      <VaultFormDialog open={editing} onOpenChange={setEditing} vault={vault} />
      <ExportDialog vault={vault} open={exporting} onOpenChange={setExporting} />
      <ConfirmDialog
        open={deleting}
        onOpenChange={setDeleting}
        title={`Delete ${vault.name}?`}
        description={`Its ${secretCount} ${secretCount === 1 ? "secret goes" : "secrets go"} with it. You can restore it from the trash for ${trashDays} ${trashDays === 1 ? "day" : "days"}; then it's deleted for good.`}
        confirmLabel="Delete vault"
        confirmText={vault.name}
        onConfirm={onDelete}
      />
    </>
  );
}
