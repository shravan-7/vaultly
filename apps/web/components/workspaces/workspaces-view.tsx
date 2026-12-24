"use client";

import { useState } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Building2, Plus, Settings2 } from "lucide-react";
import { EmptyState, LoadError, PageHeader, buttonStyles } from "@/components/app";
import { useCurrentWorkspace } from "@/lib/workspace/hooks";
import { useWorkspaceStore } from "@/lib/workspace/store";
import { formatDate } from "@/lib/format";
import { TrashList } from "@/components/trash/trash-list";
import { useDeletedWorkspaces, useRestoreWorkspace } from "@/lib/trash/hooks";
import { CreateWorkspaceDialog } from "./create-workspace-dialog";

/**
 * WorkspacesView - every workspace you own, as a ledger
 *
 * One row per workspace: name, address, live vault and secret counts, and
 * when it was opened. The current workspace is marked; any other can be made
 * current in place. `?new=1` opens the create dialog (the switcher links here).
 */
export function WorkspacesView() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const { workspaces, current, isPending, isLoadingError, refetch } = useCurrentWorkspace();
  const setWorkspace = useWorkspaceStore((state) => state.setWorkspace);
  const [creating, setCreating] = useState(searchParams.get("new") === "1");

  const onCreateChange = (open: boolean) => {
    setCreating(open);
    if (!open && searchParams.get("new")) router.replace("/workspaces");
  };

  const newButton = (
    <button type="button" className={buttonStyles.primary} onClick={() => setCreating(true)}>
      <Plus size={15} strokeWidth={2} aria-hidden="true" />
      New workspace
    </button>
  );

  return (
    <div className="mx-auto max-w-5xl">
      <PageHeader
        title="Workspaces"
        description="Each workspace keeps its own vaults and secrets. Requests act in the current one."
        actions={workspaces.length > 0 ? newButton : undefined}
      />

      <div className="mt-8">
        {isPending ? (
          <WorkspaceRowsSkeleton />
        ) : isLoadingError ? (
          <LoadError what="your workspaces" onRetry={() => void refetch()} />
        ) : workspaces.length === 0 ? (
          <EmptyState
            icon={Building2}
            title="Create your first workspace"
            description="Vaults and secrets live inside a workspace. Name one to get started — you can add more any time."
            action={newButton}
          />
        ) : (
          <div className="border-border rounded-sm border">
            {/* On a phone each row is a card. The roles are spelled out because
                a table that isn't displayed as one loses them. */}
            <table role="table" className="block w-full text-left sm:table">
              <thead role="rowgroup" className="sr-only sm:not-sr-only sm:table-header-group">
                <tr role="row" className="border-border bg-panel border-b">
                  <th role="columnheader" scope="col" className="microcap px-4 py-3 font-normal">
                    Workspace
                  </th>
                  <th
                    role="columnheader"
                    scope="col"
                    className="microcap px-4 py-3 text-right font-normal"
                  >
                    Vaults
                  </th>
                  <th
                    role="columnheader"
                    scope="col"
                    className="microcap px-4 py-3 text-right font-normal"
                  >
                    Secrets
                  </th>
                  <th role="columnheader" scope="col" className="microcap px-4 py-3 font-normal">
                    Created
                  </th>
                  <th role="columnheader" scope="col" className="px-4 py-3">
                    <span className="sr-only">Actions</span>
                  </th>
                </tr>
              </thead>
              <tbody role="rowgroup" className="block sm:table-row-group">
                {workspaces.map((ws) => {
                  const isCurrent = ws.id === current?.id;
                  return (
                    <tr
                      key={ws.id}
                      role="row"
                      className="border-border-subtle flex flex-wrap items-center gap-x-4 gap-y-1.5 border-b px-4 py-3.5 last:border-b-0 sm:table-row sm:p-0"
                      aria-current={isCurrent ? "true" : undefined}
                    >
                      <td role="cell" className="w-full min-w-0 sm:w-auto sm:px-4 sm:py-3.5">
                        <div className="flex items-center gap-2.5">
                          <span className="text-foreground truncate text-[14px] font-medium">
                            {ws.name}
                          </span>
                          {isCurrent && (
                            <span className="border-sage-line text-sage rounded-sm border px-1.5 py-0.5 font-mono text-[11px] tracking-[0.14em] uppercase tabular-nums">
                              current
                            </span>
                          )}
                        </div>
                        <span className="text-faint mt-0.5 block font-mono text-[12px] tabular-nums">
                          {ws.slug}
                        </span>
                        {ws.ipAllowed === false && (
                          <span className="text-muted-foreground mt-0.5 block text-[12px]">
                            Not available from this network
                          </span>
                        )}
                      </td>
                      <td
                        role="cell"
                        className="before:text-faint text-foreground font-mono text-[13px] tabular-nums before:content-['Vaults_'] sm:px-4 sm:py-3.5 sm:text-right sm:before:content-none"
                      >
                        {ws.ipAllowed === false ? "–" : ws.vaultCount}
                      </td>
                      <td
                        role="cell"
                        className="before:text-faint text-foreground font-mono text-[13px] tabular-nums before:content-['Secrets_'] sm:px-4 sm:py-3.5 sm:text-right sm:before:content-none"
                      >
                        {ws.ipAllowed === false ? "–" : ws.secretCount}
                      </td>
                      <td
                        role="cell"
                        className="text-muted-foreground font-mono text-[12.5px] tabular-nums sm:px-4 sm:py-3.5"
                      >
                        {formatDate(ws.createdAt)}
                      </td>
                      <td role="cell" className="ml-auto sm:px-4 sm:py-3.5">
                        <div className="flex justify-end gap-1">
                          {!isCurrent && (
                            <button
                              type="button"
                              className={buttonStyles.ghost}
                              onClick={() => setWorkspace(ws.id)}
                              aria-label={`Switch to ${ws.name}`}
                            >
                              Switch
                            </button>
                          )}
                          <Link
                            href="/settings/workspace"
                            onClick={() => setWorkspace(ws.id)}
                            className={`${buttonStyles.ghost}`}
                            aria-label={`Settings for ${ws.name}`}
                          >
                            <Settings2 size={14} strokeWidth={1.75} aria-hidden="true" />
                            Settings
                          </Link>
                        </div>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </div>

      <DeletedWorkspaces />

      <CreateWorkspaceDialog open={creating} onOpenChange={onCreateChange} />
    </div>
  );
}

/** What you deleted and can still get back; nothing when there's none. */
function DeletedWorkspaces() {
  const deleted = useDeletedWorkspaces();
  const restore = useRestoreWorkspace();
  if (!deleted.data?.length) return null;
  return (
    <section className="mt-10">
      <h2 className="text-foreground mb-3 text-[16px] font-medium">Deleted workspaces</h2>
      <TrashList
        label="Deleted workspaces"
        items={deleted.data.map((ws) => ({
          id: ws.id,
          name: ws.name,
          detail: ws.slug,
          deletedAt: ws.deletedAt,
          restore: () => restore.mutateAsync(ws.id),
        }))}
      />
    </section>
  );
}

function WorkspaceRowsSkeleton() {
  return (
    <div className="border-border rounded-sm border" aria-busy="true" aria-label="Loading">
      {[0, 1, 2].map((i) => (
        <div
          key={i}
          className="border-border-subtle flex items-center gap-6 border-b px-4 py-4 last:border-b-0"
        >
          <span className="bg-muted block h-3.5 w-40 animate-pulse rounded-sm" />
          <span className="bg-muted ml-auto block h-3 w-24 animate-pulse rounded-sm" />
        </div>
      ))}
    </div>
  );
}
