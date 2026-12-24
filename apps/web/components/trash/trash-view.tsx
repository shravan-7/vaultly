"use client";

import { Trash2 } from "lucide-react";
import { EmptyState, LoadError, PageHeader, buttonStyles } from "@/components/app";
import { WorkspaceGate } from "@/components/app/workspace-gate";
import { RequirePermission } from "@/components/app/require-permission";
import { useTrashDays } from "@/lib/instance";
import { useDeletedVaults, useRestoreFromTrash, useTrashedSecrets } from "@/lib/trash/hooks";
import { TrashList } from "./trash-list";

/** Deleted vaults and secrets, until the nightly purge takes them. */
export function TrashView() {
  const days = useTrashDays();
  return (
    <div className="mx-auto max-w-5xl">
      <PageHeader
        title="Trash"
        description={`Deleted vaults and secrets can be restored for ${days} ${days === 1 ? "day" : "days"}. Then they're deleted for good.`}
      />
      <WorkspaceGate>
        {() => (
          <RequirePermission
            permission="trash_secrets"
            what="The trash"
            who="the workspace's owner and admins"
          >
            <TrashContents />
          </RequirePermission>
        )}
      </WorkspaceGate>
    </div>
  );
}

function TrashContents() {
  const vaults = useDeletedVaults();
  const secrets = useTrashedSecrets();
  const restore = useRestoreFromTrash();

  if (vaults.isPending || secrets.isPending) {
    return (
      <div className="bg-muted mt-8 h-40 animate-pulse rounded-sm" aria-busy="true">
        <span role="status" className="sr-only">
          Loading the trash
        </span>
      </div>
    );
  }
  if (vaults.isLoadingError || secrets.isLoadingError) {
    return (
      <div className="mt-8">
        <LoadError
          what="the trash"
          onRetry={() => void Promise.all([vaults.refetch(), secrets.refetch()])}
        />
      </div>
    );
  }
  const deletedVaults = vaults.data?.pages.flatMap((p) => p.vaults) ?? [];
  const trashed = secrets.data?.pages.flatMap((p) => p.results) ?? [];
  if (deletedVaults.length === 0 && trashed.length === 0) {
    return (
      <div className="mt-8">
        <EmptyState
          icon={Trash2}
          title="The trash is empty"
          description="Secrets and vaults you delete wait here first."
        />
      </div>
    );
  }
  return (
    <div className="mt-8 space-y-10">
      {deletedVaults.length > 0 && (
        <section>
          <h2 className="text-foreground mb-3 text-[16px] font-medium">Vaults</h2>
          <TrashList
            label="Deleted vaults"
            items={deletedVaults.map((v) => ({
              id: v.id,
              name: v.name,
              detail: `${v.secretCount ?? 0} ${v.secretCount === 1 ? "secret" : "secrets"}`,
              deletedAt: v.deletedAt,
              restore: () => restore.vault.mutateAsync(v.id),
            }))}
          />
          <More query={vaults} />
        </section>
      )}
      {trashed.length > 0 && (
        <section>
          <h2 className="text-foreground mb-3 text-[16px] font-medium">Secrets</h2>
          <TrashList
            label="Deleted secrets"
            items={trashed.map((s) => ({
              id: s.id,
              name: s.label,
              detail: `in ${s.vaultName}`,
              deletedAt: s.deletedAt,
              restore: () => restore.secret.mutateAsync({ vaultId: s.vaultId, id: s.id }),
            }))}
          />
          <More query={secrets} />
        </section>
      )}
    </div>
  );
}

function More({
  query,
}: {
  query: { hasNextPage: boolean; isFetchingNextPage: boolean; fetchNextPage: () => unknown };
}) {
  if (!query.hasNextPage) return null;
  return (
    <button
      type="button"
      className={`${buttonStyles.outline} mt-4`}
      disabled={query.isFetchingNextPage}
      onClick={() => void query.fetchNextPage()}
    >
      {query.isFetchingNextPage ? "Loading…" : "Show more"}
    </button>
  );
}
