"use client";

import { useState } from "react";
import { getErrorMessage } from "@/lib/api-errors";
import { Modal } from "./modal";
import { buttonStyles, fieldStyles, labelStyles } from "./styles";

/**
 * ConfirmDialog - the gate in front of an irreversible action
 *
 * States what will happen and, when `confirmText` is set, asks the user to
 * type it back, so a destructive click is never an accident. The confirm
 * button is the one place red is earned. `onConfirm` may reject; the dialog
 * then stays open and shows why.
 */

interface ConfirmDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description: React.ReactNode;
  confirmLabel: string;
  /** If set, the user must type this exactly to enable the confirm button. */
  confirmText?: string;
  onConfirm: () => Promise<void>;
}

export function ConfirmDialog({
  open,
  onOpenChange,
  title,
  description,
  confirmLabel,
  confirmText,
  onConfirm,
}: ConfirmDialogProps) {
  const [typed, setTyped] = useState("");
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const armed = !confirmText || typed === confirmText;

  const handleOpenChange = (next: boolean) => {
    if (pending) return;
    if (!next) {
      setTyped("");
      setError(null);
    }
    onOpenChange(next);
  };

  const confirm = async () => {
    setPending(true);
    setError(null);
    try {
      await onConfirm();
      setTyped("");
      onOpenChange(false);
    } catch (err) {
      setError(getErrorMessage(err));
    } finally {
      setPending(false);
    }
  };

  return (
    <Modal
      open={open}
      onOpenChange={handleOpenChange}
      title={title}
      description={description}
      width="sm"
    >
      <form
        onSubmit={(event) => {
          event.preventDefault();
          if (armed && !pending) void confirm();
        }}
      >
        {confirmText && (
          <div>
            <label htmlFor="confirm-text" className={labelStyles}>
              Type{" "}
              <span className="text-foreground tracking-normal normal-case">{confirmText}</span> to
              confirm
            </label>
            <input
              id="confirm-text"
              autoComplete="off"
              spellCheck={false}
              value={typed}
              onChange={(event) => setTyped(event.target.value)}
              disabled={pending}
              className={`${fieldStyles} mt-2`}
            />
          </div>
        )}
        {error && (
          <p role="alert" className="text-error mt-4 font-mono text-[12px] tabular-nums">
            {error}
          </p>
        )}
        <div className="mt-6 flex justify-end gap-3">
          <button
            type="button"
            className={buttonStyles.outline}
            onClick={() => handleOpenChange(false)}
            disabled={pending}
          >
            Cancel
          </button>
          <button type="submit" className={buttonStyles.danger} disabled={!armed || pending}>
            {pending ? "Working…" : confirmLabel}
          </button>
        </div>
      </form>
    </Modal>
  );
}
