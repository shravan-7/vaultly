"use client";

import { useState } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Building2, Plus, Settings2 } from "lucide-react";
import { EmptyState, LoadError, PageHeader, buttonStyles, Mark } from "@/components/app";
import { useCurrentWorkspace } from "@/lib/workspace/hooks";
import { useWorkspaceStore } from "@/lib/workspace/store";
import { Loading } from "@/components/app/loading";
import { count } from "@/lib/format";
import type { Workspace } from "@/types";
import { TrashList } from "@/components/trash/trash-list";
import { useDeletedWorkspaces, useRestoreWorkspace } from "@/lib/trash/hooks";
import { CreateWorkspaceDialog } from "./create-workspace-dialog";

/**
 * WorkspacesView - every workspace you're in
 *
 * A card each: your role, how many people, vaults and secrets it has. The
 * current one is marked; any other can be made current in place. `?new=1`
 * opens the create dialog (the switcher links here).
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
    <div className="mx-auto max-w-6xl">
      <PageHeader
        title="Workspaces"
        description="Each workspace keeps its own vaults and secrets. You work in one at a time."
        actions={workspaces.length > 0 ? newButton : undefined}
      />

      <div className="mt-8">
        {isPending ? (
          <Loading className="border-border bg-card h-40 rounded-xl border" />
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
          <ul aria-label="Workspaces" className="grid grid-cols-1 gap-4 md:grid-cols-2">
            {workspaces.map((ws) => (
              <WorkspaceCard
                key={ws.id}
                workspace={ws}
                current={ws.id === current?.id}
                onSwitch={() => setWorkspace(ws.id)}
              />
            ))}
          </ul>
        )}
      </div>

      <DeletedWorkspaces />

      <CreateWorkspaceDialog open={creating} onOpenChange={onCreateChange} />
    </div>
  );
}

/** One workspace: your role, what's in it and who, and the way in. */
function WorkspaceCard({
  workspace: ws,
  current,
  onSwitch,
}: {
  workspace: Workspace;
  current: boolean;
  onSwitch: () => void;
}) {
  return (
    <li
      aria-current={current ? "true" : undefined}
      className={`bg-card flex min-w-0 flex-col rounded-xl border p-5 ${current ? "border-sage-line" : "border-border"}`}
    >
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <h2 className="text-foreground truncate text-[15px] font-semibold">{ws.name}</h2>
          <p className="text-faint mt-0.5 truncate font-mono text-[13px]">{ws.slug}</p>
        </div>
        <div className="flex shrink-0 gap-1.5">
          {current && <Mark tone="sage">Current</Mark>}
          <Mark>{ws.role[0]?.toUpperCase() + ws.role.slice(1)}</Mark>
        </div>
      </div>
      <p className="text-muted-foreground mt-4 text-[13.5px]">
        {ws.ipAllowed === false
          ? "Not available from this network"
          : [
              count(ws.memberCount ?? 0, "person", "people"),
              count(ws.vaultCount, "vault"),
              count(ws.secretCount, "secret"),
            ].join(" · ")}
      </p>
      <div className="mt-5 flex gap-2">
        {!current && (
          <button
            type="button"
            className={buttonStyles.outline}
            onClick={onSwitch}
            aria-label={`Switch to ${ws.name}`}
          >
            Switch
          </button>
        )}
        <Link
          href="/settings/workspace"
          onClick={onSwitch}
          className={buttonStyles.ghost}
          aria-label={`Settings for ${ws.name}`}
        >
          <Settings2 size={14} strokeWidth={1.75} aria-hidden="true" />
          Settings
        </Link>
      </div>
    </li>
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
