"use client";

import { useState } from "react";
import { Modal, buttonStyles, fieldErrorStyles, fieldStyles, labelStyles } from "@/components/app";
import { getErrorCode, getErrorMessage } from "@/lib/api-errors";

const GROUP_NAME_MAX = 64;

interface GroupNameDialogProps {
  onClose: () => void;
  title: string;
  description: string;
  name?: string;
  submitLabel: string;
  onSubmit: (name: string) => Promise<void>;
}

/** Asks for a group's name, to create or rename one. Mount it to open it. */
export function GroupNameDialog({
  onClose,
  title,
  description,
  name = "",
  submitLabel,
  onSubmit,
}: GroupNameDialogProps) {
  const [value, setValue] = useState(name);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const submit = async () => {
    if (!value.trim()) {
      setError("Name is required");
      return;
    }
    setBusy(true);
    try {
      await onSubmit(value.trim());
    } catch (err) {
      setError(
        getErrorCode(err) === "conflict"
          ? "A group with this name already exists."
          : getErrorMessage(err),
      );
      setBusy(false);
    }
  };

  return (
    <Modal
      open
      onOpenChange={(open) => !open && !busy && onClose()}
      title={title}
      description={description}
      width="sm"
    >
      <form
        noValidate
        className="space-y-5"
        onSubmit={(event) => {
          event.preventDefault();
          void submit();
        }}
      >
        <div>
          <label htmlFor="group-name" className={labelStyles}>
            Name
          </label>
          <input
            id="group-name"
            autoComplete="off"
            autoFocus
            maxLength={GROUP_NAME_MAX}
            placeholder="Backend"
            value={value}
            onChange={(e) => setValue(e.target.value)}
            aria-invalid={error ? true : undefined}
            aria-describedby={error ? "group-name-error" : undefined}
            disabled={busy}
            className={`${fieldStyles} mt-2`}
          />
          {error && (
            <p id="group-name-error" role="alert" className={fieldErrorStyles}>
              {error}
            </p>
          )}
        </div>
        <div className="flex justify-end gap-2">
          <button type="button" className={buttonStyles.ghost} onClick={onClose} disabled={busy}>
            Cancel
          </button>
          <button type="submit" className={buttonStyles.primary} disabled={busy}>
            {busy ? "Saving…" : submitLabel}
          </button>
        </div>
      </form>
    </Modal>
  );
}
