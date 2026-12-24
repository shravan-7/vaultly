"use client";

import { useState } from "react";
import {
  Modal,
  buttonStyles,
  fieldErrorStyles,
  fieldStyles,
  labelStyles,
  toast,
} from "@/components/app";
import { getErrorMessage } from "@/lib/api-errors";
import { endOfLocalDay, formatDate, todayDateInput } from "@/lib/format";
import { useExtendSecret, useUpdateSecret } from "@/lib/secrets/hooks";
import type { Secret } from "@/types";

const EXTENSIONS = [
  { days: 30, label: "30 days" },
  { days: 90, label: "90 days" },
  { days: 365, label: "1 year" },
] as const;

/**
 * ExtendSecretDialog - move a secret's expiry forward
 *
 * 30 days, 90 days or a year, counted from today or from the current expiry,
 * whichever is later; or a specific date, which goes through an ordinary
 * edit. Either way an expired secret becomes active again and its warning
 * is re-armed for the new date.
 */
export function ExtendSecretDialog({
  secret,
  open,
  onOpenChange,
}: {
  secret: Pick<Secret, "id" | "vaultId" | "status" | "expiresAt">;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const extend = useExtendSecret(secret.vaultId, secret.id);
  const update = useUpdateSecret(secret.vaultId, secret.id);
  const [date, setDate] = useState("");
  const [error, setError] = useState<string | null>(null);
  const busy = extend.isPending || update.isPending;

  const done = (until: string | null) => {
    toast.success("Expiry updated", until ? `Now expires ${formatDate(until)}.` : undefined);
    onOpenChange(false);
  };

  const byDays = async (days: 30 | 90 | 365) => {
    setError(null);
    try {
      done((await extend.mutateAsync(days)).expiresAt);
    } catch (err) {
      setError(getErrorMessage(err));
    }
  };

  const byDate = async () => {
    setError(null);
    if (date === "") {
      setError("Pick a date.");
      return;
    }
    try {
      await update.mutateAsync({ expiresAt: endOfLocalDay(date) });
      done(endOfLocalDay(date));
    } catch (err) {
      setError(getErrorMessage(err));
    }
  };

  return (
    <Modal
      open={open}
      onOpenChange={(next) => !busy && onOpenChange(next)}
      title="Extend expiry"
      description={
        secret.expiresAt
          ? `${secret.status === "expired" ? "Expired" : "Expires"} ${formatDate(secret.expiresAt)}. Extending counts from today or from that date, whichever is later.`
          : "This secret has no expiry yet."
      }
    >
      <div className="space-y-5">
        <div role="group" aria-label="Extend by" className="grid grid-cols-3 gap-2">
          {EXTENSIONS.map((e) => (
            <button
              key={e.days}
              type="button"
              className={buttonStyles.outline}
              disabled={busy}
              onClick={() => void byDays(e.days)}
            >
              {e.label}
            </button>
          ))}
        </div>
        <div>
          <label htmlFor="extend-date" className={labelStyles}>
            Or pick a date
          </label>
          <div className="mt-2 flex gap-2">
            <input
              id="extend-date"
              type="date"
              min={todayDateInput()}
              value={date}
              onChange={(e) => setDate(e.target.value)}
              className={fieldStyles}
            />
            <button
              type="button"
              className={buttonStyles.primary}
              disabled={busy}
              onClick={() => void byDate()}
            >
              Set date
            </button>
          </div>
        </div>
        {error && (
          <p role="alert" className={fieldErrorStyles}>
            {error}
          </p>
        )}
      </div>
    </Modal>
  );
}
