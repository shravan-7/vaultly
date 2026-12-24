"use client";

import { useId, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { ArrowLeft, UsersRound } from "lucide-react";
import {
  ConfirmDialog,
  EmptyState,
  LoadError,
  buttonStyles,
  fieldStyles,
  labelStyles,
  toast,
} from "@/components/app";
import { Loading } from "@/components/app/loading";
import { RequirePermission } from "@/components/app/require-permission";
import { getErrorCode, getErrorMessage } from "@/lib/api-errors";
import { formatDate } from "@/lib/format";
import { useGroup, useGroupActions } from "@/lib/groups/hooks";
import { useGrantees } from "@/lib/service-accounts/hooks";
import { shownEmail } from "@/lib/service-accounts/identity";
import { useAllVaults } from "@/lib/vaults/hooks";
import type { GroupDetail } from "@/types";
import { GroupNameDialog } from "./group-name-dialog";
import { GROUP_MANAGERS, count } from "./groups-view";

const personName = (p: { fullName: string; email: string }) => p.fullName || p.email;

/** GroupDetailView - who is in a group, and the vaults it opens (ADR-090). */
export function GroupDetailView({ id }: { id: string }) {
  return (
    <RequirePermission permission="manage_vault_access" what="Groups" who={GROUP_MANAGERS}>
      <Detail id={id} />
    </RequirePermission>
  );
}

function Detail({ id }: { id: string }) {
  const { data, isPending, isError, isLoadingError, error, refetch } = useGroup(id);

  if (isPending) return <Loading className="bg-muted h-64 rounded-sm" />;
  if (isError && getErrorCode(error) === "not_found") {
    return (
      <EmptyState
        icon={UsersRound}
        title="Group not found"
        description="It may have been deleted."
        action={
          <Link href="/settings/groups" className={buttonStyles.outline}>
            All groups
          </Link>
        }
      />
    );
  }
  if (isLoadingError) return <LoadError what="the group" onRetry={() => void refetch()} />;
  return <GroupPage group={data} />;
}

function GroupPage({ group }: { group: GroupDetail }) {
  const router = useRouter();
  const actions = useGroupActions();
  const people = useGrantees();
  const vaults = useAllVaults();
  const [renaming, setRenaming] = useState(false);
  const [deleting, setDeleting] = useState(false);

  const members: Item[] = group.members.map((m) => ({
    id: m.userId,
    name: personName(m),
    detail: `${shownEmail(m.email)} · ${m.role}`,
  }));
  const opened: Item[] = group.vaults.map((v) => ({
    id: v.id,
    name: v.name,
    href: `/vaults/${v.id}`,
  }));

  return (
    <div className="space-y-8">
      <div>
        <Link
          href="/settings/groups"
          className="text-muted-foreground hover:text-foreground inline-flex items-center gap-1.5 text-[13px]"
        >
          <ArrowLeft size={14} strokeWidth={1.75} aria-hidden="true" />
          Groups
        </Link>
        <div className="mt-3 flex flex-wrap items-start justify-between gap-4">
          <div className="min-w-0">
            <h2 className="text-foreground truncate text-[19px] font-semibold tracking-[-0.01em]">
              {group.name}
            </h2>
            <p className="text-faint mt-1 font-mono text-[13px] tabular-nums">
              Created {formatDate(group.createdAt)}
            </p>
          </div>
          <div className="flex gap-2">
            <button type="button" className={buttonStyles.ghost} onClick={() => setRenaming(true)}>
              Rename
            </button>
            <button type="button" className={buttonStyles.ghost} onClick={() => setDeleting(true)}>
              Delete
            </button>
          </div>
        </div>
      </div>

      <ItemsSection
        group={group}
        kind="members"
        title="People"
        empty="Nobody is in it yet."
        pick="Add someone"
        items={members}
        candidates={people.data?.map((p) => ({
          id: p.userId,
          name: `${personName(p)} (${p.email})`,
        }))}
        removeText={(name) =>
          `${name} keeps the vaults they can open some other way. Their share links into the others stop working.`
        }
      />
      <ItemsSection
        group={group}
        kind="vaults"
        title="Vaults"
        empty="It opens no vaults yet."
        pick="Add a vault"
        items={opened}
        candidates={vaults.data}
        removeText={(name) =>
          `People in ${group.name} keep ${name} if they can open it some other way. Otherwise their share links into it stop working too.`
        }
      />

      {renaming && (
        <GroupNameDialog
          title="Rename group"
          description="Its people and vaults stay the same."
          name={group.name}
          submitLabel="Rename"
          onClose={() => setRenaming(false)}
          onSubmit={async (name) => {
            await actions.rename.mutateAsync({ id: group.id, name });
            setRenaming(false);
            toast.success("Group renamed");
          }}
        />
      )}
      <ConfirmDialog
        open={deleting}
        onOpenChange={setDeleting}
        title={`Delete ${group.name}?`}
        description={`${count(group.members.length, "person", "people")} will lose ${count(group.vaults.length, "vault")}, except those they can open some other way. This can't be undone.`}
        confirmLabel="Delete"
        onConfirm={async () => {
          await actions.remove.mutateAsync(group.id);
          toast.success("Group deleted", "The access it gave ended.");
          router.push("/settings/groups");
        }}
      />
    </div>
  );
}

interface Item {
  id: string;
  name: string;
  detail?: string;
  href?: string;
}

/** One of a group's two lists, with a picker to add to it. */
function ItemsSection({
  group,
  kind,
  title,
  empty,
  pick,
  items,
  candidates,
  removeText,
}: {
  group: GroupDetail;
  kind: "members" | "vaults";
  title: string;
  empty: string;
  pick: string;
  items: Item[];
  candidates: Item[] | undefined;
  removeText: (name: string) => string;
}) {
  const id = useId();
  const { add, take } = useGroupActions();
  const [chosen, setChosen] = useState("");
  const [removing, setRemoving] = useState<Item | null>(null);
  const left = candidates?.filter((c) => !items.some((i) => i.id === c.id)) ?? [];

  const onAdd = async () => {
    try {
      await add.mutateAsync({ id: group.id, kind, itemId: chosen });
      setChosen("");
    } catch (err) {
      toast.error(`Couldn't add to ${group.name}`, getErrorMessage(err));
    }
  };

  return (
    <section aria-labelledby={`${id}-title`} className="border-border bg-card rounded-xl border">
      <header className="border-border flex items-baseline justify-between gap-2 border-b px-5 py-4">
        <h3 id={`${id}-title`} className="text-foreground text-[15px] font-semibold">
          {title}
        </h3>
        <span className="text-faint font-mono text-[13px] tabular-nums">{items.length}</span>
      </header>
      <form
        className="border-border-subtle flex flex-wrap items-end gap-3 border-b px-5 py-4"
        onSubmit={(event) => {
          event.preventDefault();
          if (chosen) void onAdd();
        }}
      >
        <div className="min-w-0 flex-1 basis-56">
          <label htmlFor={`${id}-pick`} className={labelStyles}>
            {pick}
          </label>
          <select
            id={`${id}-pick`}
            value={chosen}
            onChange={(e) => setChosen(e.target.value)}
            disabled={add.isPending || left.length === 0}
            className={`${fieldStyles} mt-2`}
          >
            <option value="">
              {candidates && left.length === 0 ? "Nothing left to add" : "Choose…"}
            </option>
            {left.map((c) => (
              <option key={c.id} value={c.id}>
                {c.name}
              </option>
            ))}
          </select>
        </div>
        <button
          type="submit"
          className={buttonStyles.outline}
          disabled={!chosen || add.isPending}
          aria-label={pick}
        >
          {add.isPending ? "Adding…" : "Add"}
        </button>
      </form>
      {items.length === 0 ? (
        <p className="text-muted-foreground px-5 py-6 text-[13.5px]">{empty}</p>
      ) : (
        <ul className="divide-border-subtle divide-y" aria-label={title}>
          {items.map((item) => (
            <li key={item.id} className="flex flex-wrap items-center gap-x-4 gap-y-1 px-5 py-3">
              <span className="min-w-0 flex-1 basis-56">
                {item.href ? (
                  <Link
                    href={item.href}
                    className="text-foreground block truncate text-[14px] hover:underline"
                  >
                    {item.name}
                  </Link>
                ) : (
                  <span className="text-foreground block truncate text-[14px]">{item.name}</span>
                )}
                {item.detail && (
                  <span className="text-faint block truncate text-[13px]">{item.detail}</span>
                )}
              </span>
              <button
                type="button"
                className={buttonStyles.ghost}
                onClick={() => setRemoving(item)}
                aria-label={`Remove ${item.name}`}
              >
                Remove
              </button>
            </li>
          ))}
        </ul>
      )}
      <ConfirmDialog
        open={removing !== null}
        onOpenChange={(open) => !open && setRemoving(null)}
        title={removing ? `Remove ${removing.name} from ${group.name}?` : ""}
        description={removing ? removeText(removing.name) : ""}
        confirmLabel="Remove"
        onConfirm={async () => {
          if (removing) await take.mutateAsync({ id: group.id, kind, itemId: removing.id });
        }}
      />
    </section>
  );
}
