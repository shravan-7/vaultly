"use client";

import { useDeferredValue, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Lock, Plus, Search, Vault as VaultIcon } from "lucide-react";
import { EmptyState, LoadError, PageHeader, buttonStyles, fieldStyles } from "@/components/app";
import { WorkspaceGate } from "@/components/app/workspace-gate";
import { accessEndsLabel, useNow } from "@/lib/access/expiry";
import { formatDate } from "@/lib/format";
import { can } from "@/lib/workspace/permissions";
import { useVaults } from "@/lib/vaults/hooks";
import type { Vault, Workspace } from "@/types";
import { VaultFormDialog } from "./vault-form-dialog";
import { VaultSwatch } from "./vault-swatch";

/**
 * VaultsView - the current workspace's vaults
 *
 * A searchable ledger: color, name and description, live secret count, and
 * when the vault was made. Each row opens the vault.
 */
export function VaultsView() {
  const [creating, setCreating] = useState(false);
  const router = useRouter();

  return (
    <div className="mx-auto max-w-5xl">
      <WorkspaceGate>
        {(workspace) => (
          <>
            <PageHeader
              title="Vaults"
              description={`Groups of secrets in ${workspace.name}. Open one to see what it holds.`}
              actions={
                can(workspace.role, "manage_vaults") ? (
                  <button
                    type="button"
                    className={buttonStyles.primary}
                    onClick={() => setCreating(true)}
                  >
                    <Plus size={15} strokeWidth={2} aria-hidden="true" />
                    New vault
                  </button>
                ) : undefined
              }
            />
            <VaultList
              workspace={workspace}
              onCreate={can(workspace.role, "manage_vaults") ? () => setCreating(true) : undefined}
            />
            <VaultFormDialog
              open={creating}
              onOpenChange={setCreating}
              onCreated={(vault) => router.push(`/vaults/${vault.id}`)}
            />
          </>
        )}
      </WorkspaceGate>
    </div>
  );
}

function VaultList({
  workspace,
  onCreate,
}: {
  workspace: Workspace;
  onCreate: (() => void) | undefined;
}) {
  const [search, setSearch] = useState("");
  const deferredSearch = useDeferredValue(search.trim());
  const { data, isPending, isError, refetch } = useVaults(deferredSearch);
  const vaults = data?.vaults ?? [];
  const searching = deferredSearch !== "";

  if (!isPending && !isError && vaults.length === 0 && !searching) {
    return (
      <div className="mt-8">
        <EmptyState
          icon={VaultIcon}
          title="No vaults yet"
          description={
            onCreate
              ? `${workspace.name} is empty. Create a vault to start storing secrets.`
              : `${workspace.name} has no vaults yet. An admin or the owner can create one.`
          }
          action={
            onCreate && (
              <button type="button" className={buttonStyles.primary} onClick={onCreate}>
                <Plus size={15} strokeWidth={2} aria-hidden="true" />
                New vault
              </button>
            )
          }
        />
      </div>
    );
  }

  return (
    <div className="mt-8 space-y-4">
      <div className="relative max-w-sm">
        <Search
          size={14}
          strokeWidth={1.75}
          aria-hidden="true"
          className="text-env-cream-dim pointer-events-none absolute top-1/2 left-3 -translate-y-1/2"
        />
        <input
          type="search"
          aria-label="Search vaults"
          placeholder="Search vaults"
          value={search}
          onChange={(event) => setSearch(event.target.value)}
          className={`${fieldStyles} pl-9`}
        />
      </div>

      {isPending ? (
        <div className="border-env-line h-40 animate-pulse rounded-sm border" aria-busy="true" />
      ) : isError ? (
        <LoadError what="vaults" onRetry={() => void refetch()} />
      ) : vaults.length === 0 ? (
        <p className="text-env-cream-mid border-env-line rounded-sm border px-5 py-8 text-center text-[14px]">
          No vaults match &ldquo;{deferredSearch}&rdquo;.
        </p>
      ) : (
        <ul className="border-env-line divide-env-line-soft divide-y rounded-sm border">
          {vaults.map((vault) => (
            <li key={vault.id}>
              {vault.access === "none" ? (
                // Opens the locked page, where access can be requested.
                <Link
                  href={`/vaults/${vault.id}`}
                  aria-label={`${vault.name}: no access`}
                  className="env-no-theme hover:bg-env-cream-faint flex items-center gap-4 px-4 py-4 transition-colors sm:px-5"
                >
                  <VaultRowBody vault={vault} />
                </Link>
              ) : (
                <Link
                  href={`/vaults/${vault.id}`}
                  className="env-no-theme hover:bg-env-cream-faint group flex items-center gap-4 px-4 py-4 transition-colors sm:px-5"
                >
                  <VaultRowBody vault={vault} />
                </Link>
              )}
            </li>
          ))}
        </ul>
      )}
      {data && data.meta.total > vaults.length && (
        <p className="env-num text-env-cream-dim text-[12px]">
          Showing {vaults.length} of {data.meta.total} — refine the search to narrow it down.
        </p>
      )}
    </div>
  );
}

/**
 * One vault row. A locked vault (no access, Slice 3.1) shows its name and a
 * lock instead of its contents; a time-limited grant says until when.
 */
function VaultRowBody({ vault }: { vault: Vault }) {
  const locked = vault.access === "none";
  const now = useNow();
  return (
    <>
      <VaultSwatch color={vault.color} size="lg" />
      <span className="min-w-0 flex-1">
        <span className="text-env-cream block truncate text-[14px] font-medium">{vault.name}</span>
        {vault.description && (
          <span className="text-env-cream-mid mt-0.5 block truncate text-[13px]">
            {vault.description}
          </span>
        )}
        {vault.access === "granted" && vault.accessExpiresAt && (
          <span className="env-num text-env-cream-dim mt-0.5 block text-[12px]">
            {accessEndsLabel(vault.accessExpiresAt, now)}
          </span>
        )}
      </span>
      {locked ? (
        <span className="text-env-cream-dim inline-flex shrink-0 items-center gap-1.5 text-[12.5px]">
          <Lock size={13} strokeWidth={1.75} aria-hidden="true" />
          No access
        </span>
      ) : (
        <span className="env-num text-env-cream-strong shrink-0 text-right text-[12.5px] tabular-nums">
          {vault.secretCount ?? 0} {vault.secretCount === 1 ? "secret" : "secrets"}
        </span>
      )}
      <span className="env-num text-env-cream-dim hidden w-28 shrink-0 text-right text-[12px] sm:block">
        {formatDate(vault.createdAt)}
      </span>
    </>
  );
}
