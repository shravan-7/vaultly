"use client";

import { useState } from "react";
import { Send } from "lucide-react";
import {
  Modal,
  buttonStyles,
  fieldErrorStyles,
  fieldStyles,
  labelStyles,
  toast,
} from "@/components/app";
import { getErrorMessage } from "@/lib/api-errors";
import { useAllMyRequests, useRequestAccess, useWithdrawRequest } from "@/lib/access/hooks";
import { ACCESS_REQUEST_TEXT_MAX } from "@/services/access-requests";
import { Loading } from "@/components/app/loading";

/**
 * RequestAccess - ask for a vault you can't open (Slice 3.2)
 *
 * "Request access" opens a short form with an optional message. While the
 * request is pending the control reads "Requested" and offers to withdraw.
 * Someone who asked before (their access expired, say) "Requests again".
 */
export function RequestAccess({
  vaultId,
  vaultName,
  inRow = false,
}: {
  vaultId: string;
  vaultName: string;
  /** In a list: quieter, and the vault's page is where to withdraw. */
  inRow?: boolean;
}) {
  const requests = useAllMyRequests();
  const withdraw = useWithdrawRequest();
  const [open, setOpen] = useState(false);
  const forVault = requests.data?.filter((r) => r.vaultId === vaultId) ?? [];
  const mine = forVault.find((r) => r.status === "pending");
  const askedBefore = forVault.length > 0;

  if (inRow && (requests.isPending || mine)) {
    return <span className="text-muted-foreground text-sm">{mine ? "Requested" : ""}</span>;
  }
  if (requests.isPending) {
    return <Loading className="bg-muted h-9 w-36 rounded-sm" />;
  }
  if (mine) {
    return (
      <div className="flex flex-wrap items-center justify-center gap-3">
        <span className="text-muted-foreground text-sm">
          Requested. An owner or admin will decide.
        </span>
        <button
          type="button"
          className={buttonStyles.ghost}
          disabled={withdraw.isPending}
          onClick={async () => {
            try {
              await withdraw.mutateAsync(mine.id);
              toast.success("Request withdrawn", `You're no longer asking for ${vaultName}.`);
            } catch (err) {
              toast.error("Couldn't withdraw the request", getErrorMessage(err));
            }
          }}
        >
          Withdraw
        </button>
      </div>
    );
  }
  return (
    <>
      <button
        type="button"
        className={inRow ? buttonStyles.outline : buttonStyles.primary}
        aria-label={inRow ? `Request access to ${vaultName}` : undefined}
        onClick={() => setOpen(true)}
      >
        <Send size={17} strokeWidth={1.75} aria-hidden="true" />
        {askedBefore ? "Request again" : "Request access"}
      </button>
      <RequestDialog open={open} onOpenChange={setOpen} vaultId={vaultId} vaultName={vaultName} />
    </>
  );
}

function RequestDialog({
  open,
  onOpenChange,
  vaultId,
  vaultName,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  vaultId: string;
  vaultName: string;
}) {
  const request = useRequestAccess();
  const [message, setMessage] = useState("");
  const [error, setError] = useState<string | null>(null);

  const close = (next: boolean) => {
    if (request.isPending) return;
    if (!next) {
      setMessage("");
      setError(null);
    }
    onOpenChange(next);
  };

  const submit = async () => {
    setError(null);
    try {
      await request.mutateAsync({ vaultId, message });
      toast.success("Access requested", `The workspace's owners and admins were told.`);
      close(false);
    } catch (err) {
      setError(getErrorMessage(err));
    }
  };

  return (
    <Modal
      open={open}
      onOpenChange={close}
      title={`Request access to ${vaultName}`}
      description="An owner or admin will approve or decline. You'll get an email either way."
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
          <label htmlFor="request-message" className={labelStyles}>
            Message (optional)
          </label>
          <textarea
            id="request-message"
            rows={3}
            maxLength={ACCESS_REQUEST_TEXT_MAX}
            value={message}
            onChange={(e) => setMessage(e.target.value)}
            disabled={request.isPending}
            placeholder="What do you need it for?"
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
            onClick={() => close(false)}
            disabled={request.isPending}
          >
            Cancel
          </button>
          <button type="submit" className={buttonStyles.primary} disabled={request.isPending}>
            {request.isPending ? "Sending…" : "Send request"}
          </button>
        </div>
      </form>
    </Modal>
  );
}
