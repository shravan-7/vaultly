"use client";

import { useState } from "react";
import { Bookmark, Pencil, Trash2 } from "lucide-react";
import {
  ConfirmDialog,
  Modal,
  buttonStyles,
  fieldErrorStyles,
  fieldStyles,
  labelStyles,
  toast,
} from "@/components/app";
import { getErrorMessage } from "@/lib/api-errors";
import {
  useDeleteSavedFilter,
  useRenameSavedFilter,
  useSaveFilter,
  useSavedFilters,
} from "@/lib/saved-filters/hooks";
import { NO_FILTERS, type SecretFilters } from "@/lib/secrets/filters";
import { SAVED_FILTER_LIMIT_HINT } from "@/lib/saved-filters/constants";
import type { SavedFilter } from "@/services/saved-filters";

/** Fills in anything a saved filter lacks, so an older one still applies. */
function toFilters(saved: SavedFilter): SecretFilters {
  const f = saved.filters;
  return {
    q: f.q ?? "",
    types: f.types ?? [],
    environments: f.environments ?? [],
    statuses: f.statuses ?? [],
    tags: f.tags ?? [],
    tagMatch: f.tagMatch === "any" ? "any" : NO_FILTERS.tagMatch,
  };
}

/**
 * SavedFiltersMenu - the filters a person saved for this vault
 *
 * Apply one in a click, rename it or delete it. They are private to the
 * person and kept per workspace (Slice 5.5).
 */
export function SavedFiltersMenu({
  vaultId,
  onApply,
}: {
  vaultId: string;
  onApply: (filters: SecretFilters) => void;
}) {
  const { data: saved = [] } = useSavedFilters(vaultId);
  const rename = useRenameSavedFilter();
  const remove = useDeleteSavedFilter();
  const [open, setOpen] = useState(false);
  const [renaming, setRenaming] = useState<SavedFilter | null>(null);
  const [deleting, setDeleting] = useState<SavedFilter | null>(null);

  if (saved.length === 0) return null;
  return (
    <div className="relative">
      <button
        type="button"
        className={open ? buttonStyles.outline : buttonStyles.ghost}
        aria-expanded={open}
        aria-controls="saved-filters-menu"
        onClick={() => setOpen(!open)}
      >
        <Bookmark size={14} strokeWidth={1.75} aria-hidden="true" />
        Saved
        <span className="env-num text-[11px]">({saved.length})</span>
      </button>
      {open && (
        <ul
          id="saved-filters-menu"
          aria-label="Saved filters"
          className="bg-env-ink-2 border-env-line env-shadow-paper-soft absolute right-0 z-20 mt-2 w-72 divide-y rounded-sm border"
        >
          {saved.map((f) => (
            <li key={f.id} className="border-env-line-soft flex items-center gap-1 px-2 py-1.5">
              <button
                type="button"
                className="text-env-cream hover:bg-env-cream-faint min-w-0 flex-1 truncate rounded-sm px-2 py-1.5 text-left text-[13px]"
                onClick={() => {
                  onApply(toFilters(f));
                  setOpen(false);
                }}
              >
                {f.name}
              </button>
              <button
                type="button"
                aria-label={`Rename ${f.name}`}
                className="text-env-cream-dim hover:text-env-cream flex size-8 items-center justify-center rounded-sm"
                onClick={() => setRenaming(f)}
              >
                <Pencil size={13} strokeWidth={1.75} aria-hidden="true" />
              </button>
              <button
                type="button"
                aria-label={`Delete ${f.name}`}
                className="text-env-cream-dim hover:text-env-red-ink flex size-8 items-center justify-center rounded-sm"
                onClick={() => setDeleting(f)}
              >
                <Trash2 size={13} strokeWidth={1.75} aria-hidden="true" />
              </button>
            </li>
          ))}
        </ul>
      )}
      <NameDialog
        key={renaming?.id ?? "rename"}
        open={!!renaming}
        onOpenChange={(next) => !next && setRenaming(null)}
        title="Rename saved filter"
        confirmLabel="Rename"
        initial={renaming?.name ?? ""}
        onSubmit={async (name) => {
          if (!renaming) return;
          await rename.mutateAsync({ id: renaming.id, name });
          toast.success("Saved filter renamed");
        }}
      />
      <ConfirmDialog
        open={!!deleting}
        onOpenChange={(next) => !next && setDeleting(null)}
        title={`Delete “${deleting?.name ?? ""}”?`}
        description="The saved filter is removed. The secrets it matched aren't touched."
        confirmLabel="Delete filter"
        onConfirm={async () => {
          if (!deleting) return;
          await remove.mutateAsync(deleting.id);
          toast.success("Saved filter deleted");
        }}
      />
    </div>
  );
}

/** SaveFilterButton - "Save filter": names the filters now on the list. */
export function SaveFilterButton({
  vaultId,
  filters,
}: {
  vaultId: string;
  filters: SecretFilters;
}) {
  const save = useSaveFilter(vaultId);
  const [open, setOpen] = useState(false);
  return (
    <>
      <button
        type="button"
        className={`${buttonStyles.ghost} h-6 px-2 text-[12px]`}
        onClick={() => setOpen(true)}
      >
        Save filter
      </button>
      <NameDialog
        key={open ? "open" : "closed"}
        open={open}
        onOpenChange={setOpen}
        title="Save this filter"
        description={`Keep these filters to come back to them in one click. ${SAVED_FILTER_LIMIT_HINT}`}
        confirmLabel="Save filter"
        initial=""
        onSubmit={async (name) => {
          await save.mutateAsync({ name, filters });
          toast.success("Filter saved", name);
        }}
      />
    </>
  );
}

/** NameDialog - asks for a name; stays open and says why if saving fails. */
function NameDialog({
  open,
  onOpenChange,
  title,
  description,
  confirmLabel,
  initial,
  onSubmit,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description?: string;
  confirmLabel: string;
  initial: string;
  onSubmit: (name: string) => Promise<void>;
}) {
  const [name, setName] = useState(initial);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const submit = async () => {
    const trimmed = name.trim();
    if (trimmed === "") {
      setError("Give it a name.");
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await onSubmit(trimmed);
      onOpenChange(false);
    } catch (err) {
      setError(getErrorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal
      open={open}
      onOpenChange={(next) => !busy && onOpenChange(next)}
      title={title}
      description={description}
    >
      <form
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          void submit();
        }}
      >
        <div>
          <label htmlFor="saved-filter-name" className={labelStyles}>
            Name
          </label>
          <input
            id="saved-filter-name"
            autoFocus
            maxLength={64}
            value={name}
            onChange={(event) => setName(event.target.value)}
            className={`${fieldStyles} mt-2`}
          />
          {error && (
            <p role="alert" className={fieldErrorStyles}>
              {error}
            </p>
          )}
        </div>
        <div className="flex justify-end gap-3">
          <button
            type="button"
            className={buttonStyles.outline}
            onClick={() => onOpenChange(false)}
            disabled={busy}
          >
            Cancel
          </button>
          <button type="submit" className={buttonStyles.primary} disabled={busy}>
            {busy ? "Saving…" : confirmLabel}
          </button>
        </div>
      </form>
    </Modal>
  );
}
