"use client";

import { useState } from "react";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { ArrowLeft, Download, FileUp, Inbox, Pencil, Trash2 } from "lucide-react";
import { ConfirmDialog, PageHeader, tabBar, tabStyle, toast } from "@/components/app";
import { MoreMenu, type MoreItem } from "@/components/app/more-menu";
import { NewSecret } from "@/components/secrets/new-secret";
import { SecretList } from "@/components/secrets/secret-list";
import { accessEnds, useNow } from "@/lib/access/expiry";
import { count, formatDate } from "@/lib/format";
import { useDocumentTitle } from "@/hooks/use-document-title";
import { useTrashDays } from "@/lib/instance";
import { useShareLinksEnabled } from "@/lib/shares/hooks";
import { useDeleteVault } from "@/lib/vaults/hooks";
import { useCan } from "@/lib/workspace/permissions";
import type { Vault } from "@/types";
import { AskSecretDialog } from "@/components/shares/ask-secret-dialog";
import { ExportDialog } from "./export-dialog";
import { VaultAccessPanel } from "./vault-access";
import { VaultActivity } from "./vault-activity";
import { VaultFormDialog } from "./vault-form-dialog";
import { VaultLoader } from "./vault-loader";
import { VaultSwatch } from "./vault-swatch";

/**
 * VaultDetail - one vault
 *
 * Its secrets first; who can open it and what happened in it are tabs, for
 * those who may see them. One main button, the rest behind "More".
 */
export function VaultDetail({ vaultId }: { vaultId: string }) {
  return (
    <div className="mx-auto max-w-6xl">
      <Link
        href="/vaults"
        className="text-muted-foreground hover:text-foreground mb-5 inline-flex items-center gap-1.5 text-[13px] transition-colors lg:hidden"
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

  const [asking, setAsking] = useState(false);
  const sharingOn = useShareLinksEnabled();
  const pathname = usePathname();
  const asked = useSearchParams().get("tab");
  const tabs = [
    { value: "secrets", label: "Secrets", show: true },
    { value: "access", label: "Access", show: allowed("manage_vault_access") },
    { value: "activity", label: "Activity", show: allowed("view_audit") },
  ].filter((t) => t.show);
  const tab = tabs.find((t) => t.value === asked)?.value ?? "secrets";

  const more: MoreItem[] = [
    ...(allowed("edit_secrets")
      ? [
          {
            label: "Import secrets",
            icon: FileUp,
            onSelect: () => router.push(`/vaults/${vault.id}/import`),
          },
        ]
      : []),
    ...(allowed("edit_secrets") && sharingOn
      ? [{ label: "Ask for a secret", icon: Inbox, onSelect: () => setAsking(true) }]
      : []),
    ...(allowed("reveal_secrets")
      ? [{ label: "Export", icon: Download, onSelect: () => setExporting(true) }]
      : []),
    ...(allowed("manage_vaults")
      ? [
          { label: "Edit vault", icon: Pencil, onSelect: () => setEditing(true) },
          { label: "Delete vault", icon: Trash2, onSelect: () => setDeleting(true) },
        ]
      : []),
  ];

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
          <>
            <MoreMenu items={more} />
            {/* An empty vault offers it in the list's place. */}
            {allowed("edit_secrets") && secretCount > 0 && <NewSecret vault={vault} />}
          </>
        }
      />
      <dl className="text-muted-foreground mt-3 flex flex-wrap items-center gap-x-5 gap-y-2 text-[13px]">
        <div className="flex items-center gap-2">
          <dt className="sr-only">Color</dt>
          <dd>
            <VaultSwatch color={vault.color} size="lg" />
          </dd>
        </div>
        <div>
          <dt className="sr-only">Secrets</dt>
          <dd>{count(secretCount, "secret")}</dd>
        </div>
        {vault.access === "granted" && (
          <div className="flex gap-1.5">
            <dt>Your access</dt>
            <dd className="text-foreground">
              {vault.accessExpiresAt ? accessEnds(vault.accessExpiresAt, now) : "permanent"}
            </dd>
          </div>
        )}
        <div className="flex gap-1.5">
          <dt>Created</dt>
          <dd>{formatDate(vault.createdAt)}</dd>
        </div>
      </dl>

      {tabs.length > 1 && (
        <nav aria-label="Vault" className={`${tabBar} mt-6`}>
          {tabs.map((t) => (
            <Link
              key={t.value}
              href={t.value === "secrets" ? pathname : `${pathname}?tab=${t.value}`}
              scroll={false}
              aria-current={t.value === tab ? "page" : undefined}
              className={tabStyle(t.value === tab)}
            >
              {t.label}
            </Link>
          ))}
        </nav>
      )}
      <div className="mt-6">
        {tab === "access" ? (
          <VaultAccessPanel vault={vault} />
        ) : tab === "activity" ? (
          <VaultActivity vaultId={vault.id} />
        ) : (
          // Keyed: another vault starts with its own search and filter state.
          <SecretList key={vault.id} vault={vault} />
        )}
      </div>

      {asking && <AskSecretDialog vault={vault} onClose={() => setAsking(false)} />}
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
