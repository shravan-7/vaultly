"use client";

import { useState } from "react";
import { CalendarClock, FolderInput, RotateCcw, Tags, Trash2 } from "lucide-react";
import {
  ConfirmDialog,
  Modal,
  buttonStyles,
  fieldErrorStyles,
  labelStyles,
  toast,
} from "@/components/app";
import { getErrorMessage } from "@/lib/api-errors";
import { useTrashDays } from "@/lib/instance";
import { useBulkSecrets, useWorkspaceTags } from "@/lib/secrets/hooks";
import { useCan } from "@/lib/workspace/permissions";
import { SECRET_BULK_MAX, type Secret, type SecretBulkInput, type Vault } from "@/types";
import { PlaceSecretsDialog } from "./place-secrets-dialog";
import { TagInput } from "./tag-input";

type Open = "place" | "tags" | "extend" | "trash" | null;

const count = (n: number) => `${n} secret${n === 1 ? "" : "s"}`;

/**
 * BulkBar - what to do with the secrets ticked in a vault's list (ADR-088)
 *
 * Every change is to all of them or none. Those in the trash can only be
 * restored, so a mix of both offers nothing until one kind is left.
 */
export function BulkBar({
  vault,
  selected,
  onClear,
}: {
  vault: Vault;
  selected: Secret[];
  onClear: () => void;
}) {
  const allowed = useCan();
  const trashDays = useTrashDays();
  const bulk = useBulkSecrets(vault.id);
  const [open, setOpen] = useState<Open>(null);
  const close = () => setOpen(null);

  const trashed = selected.filter((s) => s.status === "trashed").length;
  const tooMany = selected.length > SECRET_BULK_MAX;
  const mixed = trashed > 0 && trashed < selected.length;
  const secretIds = selected.map((s) => s.id);

  const change = async (input: Omit<SecretBulkInput, "secretIds">, done: string) => {
    await bulk.mutateAsync({ ...input, secretIds });
    toast.success(done);
    onClear();
  };

  const restore = async () => {
    try {
      await change({ action: "restore" }, `${count(selected.length)} restored`);
    } catch (err) {
      toast.error("Couldn't restore them", getErrorMessage(err));
    }
  };

  return (
    <div
      role="group"
      aria-label="Selected secrets"
      className="border-border bg-background sticky top-2 z-20 flex flex-wrap items-center gap-2 rounded-lg border px-4 py-2.5"
    >
      <p role="status" className="text-foreground mr-auto text-[14px]">
        {selected.length} selected
        {tooMany && ` · up to ${SECRET_BULK_MAX} at a time`}
        {!tooMany && mixed && " · some are in the trash, so untick those or the others"}
      </p>
      {!tooMany && trashed === 0 && (
        <>
          {allowed("edit_secrets") && (
            <>
              <button
                type="button"
                className={buttonStyles.outline}
                onClick={() => setOpen("place")}
              >
                <FolderInput size={14} strokeWidth={1.75} aria-hidden="true" />
                {allowed("trash_secrets") ? "Move or copy" : "Copy"}
              </button>
              <button
                type="button"
                className={buttonStyles.outline}
                onClick={() => setOpen("tags")}
              >
                <Tags size={14} strokeWidth={1.75} aria-hidden="true" />
                Tags
              </button>
              <button
                type="button"
                className={buttonStyles.outline}
                onClick={() => setOpen("extend")}
              >
                <CalendarClock size={14} strokeWidth={1.75} aria-hidden="true" />
                Extend
              </button>
            </>
          )}
          {allowed("trash_secrets") && (
            <button type="button" className={buttonStyles.ghost} onClick={() => setOpen("trash")}>
              <Trash2 size={14} strokeWidth={1.75} aria-hidden="true" />
              Delete
            </button>
          )}
        </>
      )}
      {!tooMany && !mixed && trashed > 0 && allowed("trash_secrets") && (
        <button
          type="button"
          className={buttonStyles.primary}
          disabled={bulk.isPending}
          onClick={() => void restore()}
        >
          <RotateCcw size={14} strokeWidth={1.75} aria-hidden="true" />
          Restore
        </button>
      )}
      <button type="button" className={buttonStyles.ghost} onClick={onClear}>
        Clear
      </button>

      {/* Mounted while open, so each starts empty. */}
      {open === "place" && (
        <PlaceSecretsDialog
          vault={vault}
          secrets={selected}
          open
          onOpenChange={close}
          onDone={onClear}
        />
      )}
      {open === "tags" && (
        <TagsDialog selected={selected} busy={bulk.isPending} onClose={close} onSave={change} />
      )}
      {open === "extend" && (
        <ExtendDialog n={selected.length} busy={bulk.isPending} onClose={close} onSave={change} />
      )}
      <ConfirmDialog
        open={open === "trash"}
        onOpenChange={(next) => !next && close()}
        title={`Delete ${count(selected.length)}?`}
        description={`They move to the trash, and can be restored for ${trashDays} days. Their share links stop working.`}
        confirmLabel="Move to trash"
        onConfirm={() => change({ action: "trash" }, `${count(selected.length)} moved to trash`)}
      />
    </div>
  );
}

type Save = (input: Omit<SecretBulkInput, "secretIds">, done: string) => Promise<void>;

/** Tags to add to all of them, and which of those they have to take off. */
function TagsDialog({
  selected,
  busy,
  onClose,
  onSave,
}: {
  selected: Secret[];
  busy: boolean;
  onClose: () => void;
  onSave: Save;
}) {
  const { data: workspaceTags } = useWorkspaceTags();
  const [add, setAdd] = useState<string[]>([]);
  const [remove, setRemove] = useState<string[]>([]);
  const [error, setError] = useState<string | null>(null);
  const present = [...new Set(selected.flatMap((s) => s.tags))].sort();

  const save = async () => {
    setError(null);
    if (add.length + remove.length === 0) {
      setError("Add a tag, or tick one to remove.");
      return;
    }
    try {
      await onSave(
        { action: "tag", addTags: add, removeTags: remove },
        `Tags changed on ${count(selected.length)}`,
      );
      onClose();
    } catch (err) {
      setError(getErrorMessage(err));
    }
  };

  return (
    <Modal open onOpenChange={() => !busy && onClose()} title={`Tags on ${count(selected.length)}`}>
      <div className="space-y-5">
        <div>
          <label htmlFor="bulk-tags" className={labelStyles}>
            Add
          </label>
          <TagInput
            id="bulk-tags"
            value={add}
            onChange={setAdd}
            disabled={busy}
            suggestions={(workspaceTags ?? []).map((t) => t.tag)}
          />
        </div>
        {present.length > 0 && (
          <fieldset>
            <legend className={labelStyles}>Remove</legend>
            <div className="mt-2 flex flex-wrap gap-x-5 gap-y-2 font-mono text-[13px]">
              {present.map((tag) => (
                <label key={tag} className="flex items-center gap-2">
                  <input
                    type="checkbox"
                    checked={remove.includes(tag)}
                    onChange={() =>
                      setRemove(
                        remove.includes(tag) ? remove.filter((t) => t !== tag) : [...remove, tag],
                      )
                    }
                  />
                  {tag}
                </label>
              ))}
            </div>
          </fieldset>
        )}
        {error && (
          <p role="alert" className={fieldErrorStyles}>
            {error}
          </p>
        )}
        <div className="flex justify-end gap-3">
          <button type="button" className={buttonStyles.ghost} disabled={busy} onClick={onClose}>
            Cancel
          </button>
          <button
            type="button"
            className={buttonStyles.primary}
            disabled={busy}
            onClick={() => void save()}
          >
            Save tags
          </button>
        </div>
      </div>
    </Modal>
  );
}

function ExtendDialog({
  n,
  busy,
  onClose,
  onSave,
}: {
  n: number;
  busy: boolean;
  onClose: () => void;
  onSave: Save;
}) {
  const [error, setError] = useState<string | null>(null);
  const by = async (days: 30 | 90 | 365) => {
    setError(null);
    try {
      await onSave({ action: "extend", days }, `Expiry updated on ${count(n)}`);
      onClose();
    } catch (err) {
      setError(getErrorMessage(err));
    }
  };
  return (
    <Modal
      open
      onOpenChange={() => !busy && onClose()}
      title={`Extend ${count(n)}`}
      description="Counts from today or from each one's date, whichever is later. One without an expiry gets one."
    >
      <div role="group" aria-label="Extend by" className="grid grid-cols-3 gap-2">
        {([30, 90, 365] as const).map((days) => (
          <button
            key={days}
            type="button"
            className={buttonStyles.outline}
            disabled={busy}
            onClick={() => void by(days)}
          >
            {days === 365 ? "1 year" : `${days} days`}
          </button>
        ))}
      </div>
      {error && (
        <p role="alert" className={fieldErrorStyles}>
          {error}
        </p>
      )}
    </Modal>
  );
}
