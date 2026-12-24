"use client";

import { RotateCcw } from "lucide-react";
import { buttonStyles, toast } from "@/components/app";
import { getErrorMessage } from "@/lib/api-errors";
import { formatDate, relativeDays } from "@/lib/format";
import { useTrashDays } from "@/lib/instance";

export interface TrashItem {
  id: string;
  name: string;
  /** Where it was, or what it holds. */
  detail: string;
  deletedAt: string | undefined;
  restore: () => Promise<unknown>;
}

/** Ticking them, to restore or delete several at once. */
export interface TrashPick {
  ticked: ReadonlySet<string>;
  onTick: (id: string) => void;
}

/** Deleted things, each with when it goes for good and a way back. */
export function TrashList({
  items,
  label,
  pick,
}: {
  items: TrashItem[];
  label: string;
  pick?: TrashPick;
}) {
  const days = useTrashDays();
  const onRestore = async (item: TrashItem) => {
    try {
      await item.restore();
      toast.success("Restored", `${item.name} is back.`);
    } catch (err) {
      toast.error(`Couldn't restore ${item.name}`, getErrorMessage(err));
    }
  };
  return (
    <ul
      aria-label={label}
      className="border-border bg-card divide-border-subtle divide-y rounded-xl border"
    >
      {items.map((item) => (
        <li key={item.id} className="flex flex-wrap items-center gap-x-4 gap-y-2 px-4 py-3">
          {pick && (
            <input
              type="checkbox"
              aria-label={`Select ${item.name}`}
              checked={pick.ticked.has(item.id)}
              onChange={() => pick.onTick(item.id)}
            />
          )}
          <div className="min-w-0 flex-1 basis-56">
            <p className="text-foreground truncate text-[14px] font-medium">{item.name}</p>
            <p className="text-muted-foreground mt-0.5 text-[13px]">
              {item.detail}
              {item.deletedAt && <DeletedFor deletedAt={item.deletedAt} days={days} />}
            </p>
          </div>
          <button
            type="button"
            className={buttonStyles.outline}
            onClick={() => void onRestore(item)}
            aria-label={`Restore ${item.name}`}
          >
            <RotateCcw size={14} strokeWidth={1.75} aria-hidden="true" />
            Restore
          </button>
        </li>
      ))}
    </ul>
  );
}

function DeletedFor({ deletedAt, days }: { deletedAt: string; days: number }) {
  const goes = new Date(new Date(deletedAt).getTime() + days * 86_400_000).toISOString();
  return (
    <>
      {" · deleted "}
      <time dateTime={deletedAt}>{formatDate(deletedAt)}</time>
      {new Date(goes) > new Date()
        ? ` · gone for good ${relativeDays(goes)}`
        : " · gone for good tonight"}
    </>
  );
}
