"use client";

import { useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { UsersRound } from "lucide-react";
import { EmptyState, LoadError, buttonStyles, toast } from "@/components/app";
import { Loading } from "@/components/app/loading";
import { RequirePermission } from "@/components/app/require-permission";
import { useGroupActions, useGroups } from "@/lib/groups/hooks";
import type { Group } from "@/types";
import { GroupNameDialog } from "./group-name-dialog";

export const GROUP_MANAGERS = "admins and the owner";

export const count = (n: number, one: string, many = `${one}s`) => `${n} ${n === 1 ? one : many}`;

/**
 * GroupsView - people who get the same vaults (ADR-090)
 *
 * Owners and admins put people and vaults in a group; everyone in it opens
 * every vault in it. Each group's page holds both lists.
 */
export function GroupsView() {
  return (
    <RequirePermission permission="manage_vault_access" what="Groups" who={GROUP_MANAGERS}>
      <Groups />
    </RequirePermission>
  );
}

function Groups() {
  const router = useRouter();
  const { data, isPending, isLoadingError, refetch } = useGroups();
  const { create } = useGroupActions();
  const [creating, setCreating] = useState(false);

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <p className="text-muted-foreground max-w-xl text-[13.5px] leading-relaxed">
          Give vaults to a team instead of one person at a time. Everyone in a group can open every
          vault in it, as their own role allows.
        </p>
        <button type="button" className={buttonStyles.primary} onClick={() => setCreating(true)}>
          New group
        </button>
      </div>

      {isPending ? (
        <Loading className="bg-muted h-40 rounded-sm" />
      ) : isLoadingError ? (
        <LoadError what="the groups" onRetry={() => void refetch()} />
      ) : data.length === 0 ? (
        <EmptyState
          icon={UsersRound}
          title="No groups"
          description="Create one for each team, then add its people and its vaults."
        />
      ) : (
        <GroupList groups={data} />
      )}

      {creating && (
        <GroupNameDialog
          title="New group"
          description="It starts with no people and no vaults."
          submitLabel="Create"
          onClose={() => setCreating(false)}
          onSubmit={async (name) => {
            const group = await create.mutateAsync(name);
            toast.success("Group created", "Add its people and its vaults.");
            router.push(`/settings/groups/${group.id}`);
          }}
        />
      )}
    </div>
  );
}

function GroupList({ groups }: { groups: Group[] }) {
  return (
    <section aria-labelledby="groups-heading" className="border-border rounded-sm border">
      <header className="border-border flex items-baseline justify-between gap-2 border-b px-5 py-4">
        <h2 id="groups-heading" className="text-foreground text-[15px] font-semibold">
          Groups
        </h2>
        <span className="text-faint font-mono text-[13px] tabular-nums">{groups.length}</span>
      </header>
      <ul className="divide-border-subtle divide-y" aria-label="Groups">
        {groups.map((g) => (
          <li key={g.id} className="flex flex-wrap items-center gap-x-4 gap-y-1 px-5 py-3.5">
            <Link
              href={`/settings/groups/${g.id}`}
              className="text-foreground min-w-0 flex-1 basis-56 truncate text-[14px] font-medium hover:underline"
            >
              {g.name}
            </Link>
            <span className="text-muted-foreground font-mono text-[13px] tabular-nums">
              {count(g.memberCount, "person", "people")} · {count(g.vaultCount, "vault")}
            </span>
          </li>
        ))}
      </ul>
    </section>
  );
}
