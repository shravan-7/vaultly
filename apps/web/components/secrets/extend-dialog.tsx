"use client";

import { useState } from "react";
import { Modal, buttonStyles, fieldErrorStyles } from "@/components/app";
import { getErrorMessage } from "@/lib/api-errors";
import { count } from "@/lib/format";

/** How much later several secrets expire. */
export function ExtendDialog({
  n,
  onClose,
  onSave,
}: {
  n: number;
  onClose: () => void;
  onSave: (days: 30 | 90 | 365) => Promise<void>;
}) {
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const by = async (days: 30 | 90 | 365) => {
    setError(null);
    setBusy(true);
    try {
      await onSave(days);
      onClose();
    } catch (err) {
      setError(getErrorMessage(err));
      setBusy(false);
    }
  };
  return (
    <Modal
      open
      onOpenChange={() => !busy && onClose()}
      title={`Extend ${count(n, "secret")}`}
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
