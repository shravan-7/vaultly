import { useDeferredValue, useState } from "react";
import { RotateCcw, Search, Trash2 } from "lucide-react";
import {
  ConfirmDialog,
  EmptyState,
  LoadError,
  PageHeader,
  buttonStyles,
  selectionBar,
  fieldStyles,
  toast,
} from "@/components/app";
import { Loading } from "@/components/app/loading";
import { RequirePermission } from "@/components/app/require-permission";
import { ShowMore } from "@/components/app/show-more";
import { WorkspaceGate } from "@/components/app/workspace-gate";
import { useNow } from "@/lib/access/expiry";
import { getErrorMessage } from "@/lib/api-errors";
import { count } from "@/lib/format";
import { useTrashDays } from "@/lib/instance";
import {
  useDeletedVaults,
  useTrashActions,
  useTrashedSecrets,
  type Trashed,
} from "@/lib/trash/hooks";
import { TrashList } from "./trash-list";

/** Deleted vaults and secrets, until the nightly purge takes them. */
export function TrashView() {
  const days = useTrashDays();
  return (
    <div>
      <PageHeader
        title="Trash"
        description={`Deleted vaults and secrets can be restored for ${days} ${days === 1 ? "day" : "days"}. Then they're deleted for good.`}
      />
      <WorkspaceGate>
        {(workspace) => (
          <RequirePermission
            permission="trash_secrets"
            what="The trash"
            who="the workspace's owner and admins"
          >
            <TrashContents key={workspace.id} />
          </RequirePermission>
        )}
      </WorkspaceGate>
    </div>
  );
}

interface Named extends Trashed {
  name: string;
  deletedAt: string | undefined;
}

function TrashContents() {
  const [find, setFind] = useState("");
  const search = useDeferredValue(find.trim());
  const vaults = useDeletedVaults();
  const secrets = useTrashedSecrets(search);
  const { restore } = useTrashActions();
  const [ticked, setTicked] = useState<ReadonlySet<string>>(new Set());

  if (vaults.isPending || secrets.isPending) {
    return <Loading className="bg-muted mt-8 h-40 rounded-sm" />;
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
  const deletedVaults = vaults.data.pages
    .flatMap((p) => p.vaults)
    .filter((v) => v.name.toLowerCase().includes(search.toLowerCase()));
  const trashed = secrets.data.pages.flatMap((p) => p.results);
  const empty = deletedVaults.length === 0 && trashed.length === 0;
  if (empty && !find) {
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
  const chosen: Named[] = [
    ...deletedVaults.map((v) => ({ id: v.id, name: v.name, deletedAt: v.deletedAt })),
    ...trashed.map((s) => ({
      id: s.id,
      vaultId: s.vaultId,
      name: s.label,
      deletedAt: s.deletedAt,
    })),
  ].filter((item) => ticked.has(item.id));
  const pick = {
    ticked,
    onTick: (id: string) => {
      const next = new Set(chosen.map((item) => item.id));
      if (!next.delete(id)) next.add(id);
      setTicked(next);
    },
  };
  return (
    <div className="mt-7 space-y-12">
      <div className="space-y-3">
        <div className="relative max-w-sm">
          <Search
            size={17}
            strokeWidth={1.75}
            aria-hidden="true"
            className="text-muted-foreground pointer-events-none absolute top-1/2 left-3.5 -translate-y-1/2"
          />
          <input
            type="search"
            autoComplete="off"
            aria-label="Find in the trash"
            placeholder="Find in the trash"
            value={find}
            onChange={(event) => setFind(event.target.value)}
            className={`${fieldStyles} pl-10.5`}
          />
        </div>
        {chosen.length > 0 && <ChosenBar chosen={chosen} onClear={() => setTicked(new Set())} />}
      </div>
      {empty && (
        <p className="text-muted-foreground text-base" role="status">
          Nothing in the trash matches.
        </p>
      )}
      {deletedVaults.length > 0 && (
        <section>
          <h2 className="mb-3">Vaults</h2>
          <TrashList
            label="Deleted vaults"
            pick={pick}
            items={deletedVaults.map((v) => ({
              id: v.id,
              name: v.name,
              detail: count(v.secretCount ?? 0, "secret"),
              deletedAt: v.deletedAt,
              restore: () => restore.mutateAsync([{ id: v.id }]),
            }))}
          />
          <ShowMore query={vaults} />
        </section>
      )}
      {trashed.length > 0 && (
        <section>
          <h2 className="mb-3">Secrets</h2>
          <TrashList
            label="Deleted secrets"
            pick={pick}
            items={trashed.map((s) => ({
              id: s.id,
              name: s.label,
              detail: `in ${s.vaultName}`,
              deletedAt: s.deletedAt,
              restore: () => restore.mutateAsync([{ id: s.id, vaultId: s.vaultId }]),
            }))}
          />
          <ShowMore query={secrets} />
        </section>
      )}
    </div>
  );
}

const DAY = 86_400_000;
/** The most the API deletes at once, of each kind. */
const MOST = 100;

/** What to do with those ticked: all back, or all gone. */
function ChosenBar({ chosen, onClear }: { chosen: Named[]; onClear: () => void }) {
  const { restore, remove } = useTrashActions();
  const [deleting, setDeleting] = useState(false);
  const now = useNow();
  const [only] = chosen;
  const what = chosen.length === 1 && only ? only.name : count(chosen.length, "item");
  // The server refuses these: a day to notice a mistake, or someone else's doing.
  const early = chosen.filter((c) => c.deletedAt && now - Date.parse(c.deletedAt) < DAY).length;
  const why =
    early > 0
      ? "For good only after a day in the trash"
      : chosen.length > MOST
        ? `For good, up to ${MOST} at a time`
        : null;

  const onRestore = async () => {
    try {
      await restore.mutateAsync(chosen);
      toast.success("Restored", `${what} ${chosen.length === 1 ? "is" : "are"} back.`);
      onClear();
    } catch (err) {
      toast.error("Couldn't restore all of them", getErrorMessage(err));
    }
  };
  return (
    <div role="group" aria-label="Selected" className={selectionBar}>
      <p role="status" className="text-foreground mr-auto text-base">
        {chosen.length} selected
        {why && <span className="text-muted-foreground"> · {why}</span>}
      </p>
      <button
        type="button"
        className={buttonStyles.primary}
        disabled={restore.isPending}
        onClick={() => void onRestore()}
      >
        <RotateCcw size={17} strokeWidth={1.75} aria-hidden="true" />
        Restore selected
      </button>
      <button
        type="button"
        className={buttonStyles.ghost}
        disabled={why !== null}
        onClick={() => setDeleting(true)}
      >
        Delete for good
      </button>
      <button type="button" className={buttonStyles.ghost} onClick={onClear}>
        Clear
      </button>
      <ConfirmDialog
        open={deleting}
        onOpenChange={setDeleting}
        title={`Delete ${what} for good?`}
        description={
          chosen.some((c) => !c.vaultId)
            ? "A vault goes with every secret in it. Nobody can bring them back; only the audit log remembers them."
            : "With every version. Nobody can bring them back; only the audit log remembers them."
        }
        confirmLabel="Delete for good"
        confirmText={chosen.length === 1 && only ? only.name : "delete"}
        onConfirm={async () => {
          await remove.mutateAsync(chosen);
          toast.success("Deleted for good", `${what} ${chosen.length === 1 ? "is" : "are"} gone.`);
          onClear();
        }}
      />
    </div>
  );
}
