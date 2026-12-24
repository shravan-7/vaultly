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
import { GRANT_DURATIONS, grantExpiry } from "@/components/vaults/vault-access";
import { useApproveRequest, useRejectRequest } from "@/lib/access/hooks";
import { getErrorMessage } from "@/lib/api-errors";
import { endOfLocalDay, formatDateTime, todayDateInput } from "@/lib/format";
import { ACCESS_REQUEST_TEXT_MAX, type AccessRequest } from "@/services/access-requests";

/** Deciding an access request (Slice 3.2): in the queue, and on the dashboard. */

export const requesterName = (r: AccessRequest) => r.requesterName || r.requesterEmail;

type ApproveDuration = (typeof GRANT_DURATIONS)[number]["value"] | "custom";

export function ApproveDialog({
  open,
  onOpenChange,
  request: r,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  request: AccessRequest;
}) {
  const approve = useApproveRequest();
  const [duration, setDuration] = useState<ApproveDuration>("1d");
  const [date, setDate] = useState("");
  const [error, setError] = useState<string | null>(null);

  const submit = async () => {
    setError(null);
    if (duration === "custom" && !date) {
      setError("Choose the last day of access.");
      return;
    }
    const expiresAt = duration === "custom" ? endOfLocalDay(date) : grantExpiry(duration);
    try {
      const done = await approve.mutateAsync({ id: r.id, expiresAt });
      toast.success(
        "Request approved",
        `${requesterName(r)} can open ${r.vaultName}${done.grantExpiresAt ? ` until ${formatDateTime(done.grantExpiresAt)}` : ""}.`,
      );
      onOpenChange(false);
    } catch (err) {
      setError(getErrorMessage(err));
    }
  };

  return (
    <Modal
      open={open}
      onOpenChange={(next) => !approve.isPending && onOpenChange(next)}
      title={`Approve ${requesterName(r)}'s request?`}
      description={`They'll be able to open ${r.vaultName} with what their role allows.`}
      width="sm"
    >
      <form
        onSubmit={(event) => {
          event.preventDefault();
          void submit();
        }}
        className="space-y-4"
      >
        <div>
          <label htmlFor={`approve-for-${r.id}`} className={labelStyles}>
            For
          </label>
          <select
            id={`approve-for-${r.id}`}
            value={duration}
            onChange={(e) => setDuration(e.target.value as ApproveDuration)}
            disabled={approve.isPending}
            className={`${fieldStyles} mt-2`}
          >
            {GRANT_DURATIONS.map((d) => (
              <option key={d.value} value={d.value}>
                {d.label}
              </option>
            ))}
            <option value="custom">Until a date…</option>
          </select>
        </div>
        {duration === "custom" && (
          <div>
            <label htmlFor={`approve-until-${r.id}`} className={labelStyles}>
              Last day of access
            </label>
            <input
              id={`approve-until-${r.id}`}
              type="date"
              min={todayDateInput()}
              value={date}
              onChange={(e) => setDate(e.target.value)}
              disabled={approve.isPending}
              className={`${fieldStyles} mt-2`}
            />
          </div>
        )}
        {error && (
          <p role="alert" className={fieldErrorStyles}>
            {error}
          </p>
        )}
        <div className="mt-6 flex justify-end gap-3">
          <button
            type="button"
            className={buttonStyles.outline}
            onClick={() => onOpenChange(false)}
            disabled={approve.isPending}
          >
            Cancel
          </button>
          <button type="submit" className={buttonStyles.primary} disabled={approve.isPending}>
            {approve.isPending ? "Approving…" : "Approve"}
          </button>
        </div>
      </form>
    </Modal>
  );
}

export function RejectDialog({
  open,
  onOpenChange,
  request: r,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  request: AccessRequest;
}) {
  const reject = useRejectRequest();
  const [reason, setReason] = useState("");
  const [error, setError] = useState<string | null>(null);

  const submit = async () => {
    setError(null);
    try {
      await reject.mutateAsync({ id: r.id, reason });
      toast.success("Request rejected", `${requesterName(r)} was told.`);
      onOpenChange(false);
    } catch (err) {
      setError(getErrorMessage(err));
    }
  };

  return (
    <Modal
      open={open}
      onOpenChange={(next) => !reject.isPending && onOpenChange(next)}
      title={`Reject ${requesterName(r)}'s request?`}
      description={`They won't get access to ${r.vaultName}. They can ask again later.`}
      width="sm"
    >
      <form
        onSubmit={(event) => {
          event.preventDefault();
          void submit();
        }}
        className="space-y-4"
      >
        <div>
          <label htmlFor={`reject-reason-${r.id}`} className={labelStyles}>
            Reason (optional, they&rsquo;ll see it)
          </label>
          <textarea
            id={`reject-reason-${r.id}`}
            rows={3}
            maxLength={ACCESS_REQUEST_TEXT_MAX}
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            disabled={reject.isPending}
            className={`${fieldStyles} mt-2 resize-y`}
          />
        </div>
        {error && (
          <p role="alert" className={fieldErrorStyles}>
            {error}
          </p>
        )}
        <div className="mt-6 flex justify-end gap-3">
          <button
            type="button"
            className={buttonStyles.outline}
            onClick={() => onOpenChange(false)}
            disabled={reject.isPending}
          >
            Cancel
          </button>
          <button type="submit" className={buttonStyles.danger} disabled={reject.isPending}>
            {reject.isPending ? "Rejecting…" : "Reject request"}
          </button>
        </div>
      </form>
    </Modal>
  );
}
