"use client";

import { useState } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Building2, Plus, Settings2 } from "lucide-react";
import { EmptyState, LoadError, PageHeader, buttonStyles } from "@/components/app";
import { useCurrentWorkspace } from "@/lib/workspace/hooks";
import { useWorkspaceStore } from "@/lib/workspace/store";
import { formatDate } from "@/lib/format";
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
  const { workspaces, current, isPending, isError, refetch } = useCurrentWorkspace();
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
        ) : isError ? (
          <LoadError what="your workspaces" onRetry={() => void refetch()} />
        ) : workspaces.length === 0 ? (
          <EmptyState
            icon={Building2}
            title="Create your first workspace"
            description="Vaults and secrets live inside a workspace. Name one to get started — you can add more any time."
            action={newButton}
          />
        ) : (
          <div className="border-env-line overflow-x-auto rounded-sm border">
            <table className="w-full min-w-[640px] text-left">
              <thead>
                <tr className="border-env-line bg-env-ink-2 border-b">
                  <th scope="col" className="env-label px-4 py-3 font-normal">
                    Workspace
                  </th>
                  <th scope="col" className="env-label px-4 py-3 text-right font-normal">
                    Vaults
                  </th>
                  <th scope="col" className="env-label px-4 py-3 text-right font-normal">
                    Secrets
                  </th>
                  <th scope="col" className="env-label px-4 py-3 font-normal">
                    Created
                  </th>
                  <th scope="col" className="px-4 py-3">
                    <span className="sr-only">Actions</span>
                  </th>
                </tr>
              </thead>
              <tbody>
                {workspaces.map((ws) => {
                  const isCurrent = ws.id === current?.id;
                  return (
                    <tr
                      key={ws.id}
                      className="border-env-line-soft border-b last:border-b-0"
                      aria-current={isCurrent ? "true" : undefined}
                    >
                      <td className="px-4 py-3.5">
                        <div className="flex items-center gap-2.5">
                          <span className="text-env-cream truncate text-[14px] font-medium">
                            {ws.name}
                          </span>
                          {isCurrent && (
                            <span className="env-num border-env-indigo-line text-env-indigo-bright rounded-sm border px-1.5 py-0.5 text-[10px] tracking-[0.14em] uppercase">
                              current
                            </span>
                          )}
                        </div>
                        <span className="env-num text-env-cream-dim mt-0.5 block text-[11.5px]">
                          {ws.slug}
                        </span>
                      </td>
                      <td className="env-num text-env-cream-strong px-4 py-3.5 text-right text-[13px] tabular-nums">
                        {ws.vaultCount}
                      </td>
                      <td className="env-num text-env-cream-strong px-4 py-3.5 text-right text-[13px] tabular-nums">
                        {ws.secretCount}
                      </td>
                      <td className="env-num text-env-cream-mid px-4 py-3.5 text-[12.5px]">
                        {formatDate(ws.createdAt)}
                      </td>
                      <td className="px-4 py-3.5">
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
                            className={`${buttonStyles.ghost} env-no-theme`}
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

      <CreateWorkspaceDialog open={creating} onOpenChange={onCreateChange} />
    </div>
  );
}

function WorkspaceRowsSkeleton() {
  return (
    <div className="border-env-line rounded-sm border" aria-busy="true" aria-label="Loading">
      {[0, 1, 2].map((i) => (
        <div
          key={i}
          className="border-env-line-soft flex items-center gap-6 border-b px-4 py-4 last:border-b-0"
        >
          <span className="bg-env-cream-faint block h-3.5 w-40 animate-pulse rounded-sm" />
          <span className="bg-env-cream-faint ml-auto block h-3 w-24 animate-pulse rounded-sm" />
        </div>
      ))}
    </div>
  );
}
