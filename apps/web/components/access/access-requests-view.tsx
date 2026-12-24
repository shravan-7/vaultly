"use client";

import { useState } from "react";
import Link from "next/link";
import { Inbox } from "lucide-react";
import {
  EmptyState,
  LoadError,
  Modal,
  PageHeader,
  buttonStyles,
  fieldErrorStyles,
  fieldStyles,
  labelStyles,
  toast,
} from "@/components/app";
import { ShowMore } from "@/components/app/show-more";
import { WorkspaceGate } from "@/components/app/workspace-gate";
import { GRANT_DURATIONS, grantExpiry } from "@/components/vaults/vault-access";
import { getErrorMessage } from "@/lib/api-errors";
import {
  useAccessRequests,
  useApproveRequest,
  useRejectRequest,
  useWithdrawRequest,
} from "@/lib/access/hooks";
import { endOfLocalDay, formatDateTime, relativeDays, todayDateInput } from "@/lib/format";
import { can } from "@/lib/workspace/permissions";
import {
  ACCESS_REQUEST_TEXT_MAX,
  type AccessRequest,
  type AccessRequestStatus,
} from "@/services/access-requests";
import type { Workspace } from "@/types";

const requesterName = (r: AccessRequest) => r.requesterName || r.requesterEmail;

/**
 * AccessRequestsView - asking for vaults, and deciding (Slice 3.2)
 *
 * Owners and admins see the pending queue first and approve (for a set
 * time, or permanently) or reject (with a reason the requester sees).
 * Everyone sees their own requests and where they stand.
 */
export function AccessRequestsView() {
  return (
    <div className="mx-auto max-w-5xl">
      <WorkspaceGate>
        {(workspace) => (
          <>
            <PageHeader
              title="Access requests"
              description={`Asking for vaults in ${workspace.name}, and the decisions.`}
            />
            {can(workspace.role, "manage_vault_access") && <RequestQueue workspace={workspace} />}
            <MyRequests />
          </>
        )}
      </WorkspaceGate>
    </div>
  );
}

function RequestQueue({ workspace }: { workspace: Workspace }) {
  const queue = useAccessRequests({ status: "pending" });
  return (
    <section aria-labelledby="request-queue" className="mt-8">
      <h2 id="request-queue" className="text-foreground text-[15px] font-semibold">
        Waiting for a decision
      </h2>
      <div className="mt-3">
        {queue.isPending ? (
          <div className="border-border h-24 animate-pulse rounded-lg border" aria-busy="true" />
        ) : queue.isLoadingError ? (
          <LoadError what="the requests" onRetry={() => void queue.refetch()} />
        ) : queue.data.length === 0 ? (
          <EmptyState
            icon={Inbox}
            title="No pending requests"
            description={`When someone in ${workspace.name} asks for a vault, it shows up here.`}
          />
        ) : (
          <>
            <ul
              className="border-border divide-border-subtle divide-y rounded-lg border"
              aria-label="Pending requests"
            >
              {queue.data.map((r) => (
                <PendingRow key={r.id} request={r} />
              ))}
            </ul>
            <ShowMore query={queue} />
          </>
        )}
      </div>
    </section>
  );
}

function PendingRow({ request: r }: { request: AccessRequest }) {
  const [deciding, setDeciding] = useState<"approve" | "reject" | null>(null);
  return (
    <li className="flex flex-wrap items-start gap-x-4 gap-y-3 px-5 py-4">
      <div className="min-w-0 flex-1">
        <p className="text-foreground text-[14px]">
          <span className="font-medium">{requesterName(r)}</span>{" "}
          <span className="text-muted-foreground">asks for</span>{" "}
          <span className="font-medium">{r.vaultName}</span>
        </p>
        <p className="text-faint mt-0.5 font-mono text-[12px] tabular-nums">
          {r.requesterEmail} · {relativeDays(r.createdAt)}
        </p>
        {r.message && (
          <p className="text-foreground mt-2 text-[13px] whitespace-pre-line">“{r.message}”</p>
        )}
      </div>
      <div className="flex shrink-0 gap-2">
        <button
          type="button"
          className={buttonStyles.primary}
          onClick={() => setDeciding("approve")}
          aria-label={`Approve ${requesterName(r)}'s request for ${r.vaultName}`}
        >
          Approve
        </button>
        <button
          type="button"
          className={buttonStyles.outline}
          onClick={() => setDeciding("reject")}
          aria-label={`Reject ${requesterName(r)}'s request for ${r.vaultName}`}
        >
          Reject
        </button>
      </div>
      <ApproveDialog
        open={deciding === "approve"}
        onOpenChange={() => setDeciding(null)}
        request={r}
      />
      <RejectDialog
        open={deciding === "reject"}
        onOpenChange={() => setDeciding(null)}
        request={r}
      />
    </li>
  );
}

type ApproveDuration = (typeof GRANT_DURATIONS)[number]["value"] | "custom";

function ApproveDialog({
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

function RejectDialog({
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

const STATUS_LABEL: Record<AccessRequestStatus, string> = {
  pending: "Pending",
  approved: "Approved",
  rejected: "Rejected",
  withdrawn: "Withdrawn",
  expired: "Expired",
};

function MyRequests() {
  const mine = useAccessRequests({ mine: true });
  const withdraw = useWithdrawRequest();
  return (
    <section aria-labelledby="my-requests" className="mt-10">
      <h2 id="my-requests" className="text-foreground text-[15px] font-semibold">
        My requests
      </h2>
      <div className="mt-3">
        {mine.isPending ? (
          <div className="border-border h-24 animate-pulse rounded-lg border" aria-busy="true" />
        ) : mine.isLoadingError ? (
          <LoadError what="your requests" onRetry={() => void mine.refetch()} />
        ) : mine.data.length === 0 ? (
          <p className="text-muted-foreground border-border rounded-lg border px-5 py-6 text-[13.5px]">
            You haven&rsquo;t asked for any vaults yet. Any locked vault shows a{" "}
            <Link href="/vaults" className="text-sage underline">
              Request access
            </Link>{" "}
            button in its page.
          </p>
        ) : (
          <>
            <ul
              className="border-border divide-border-subtle divide-y rounded-lg border"
              aria-label="My requests"
            >
              {mine.data.map((r) => (
                <li key={r.id} className="flex flex-wrap items-center gap-x-4 gap-y-2 px-5 py-3">
                  <div className="min-w-0 flex-1">
                    <p className="text-foreground text-[14px] font-medium">{r.vaultName}</p>
                    <p className="text-faint mt-0.5 text-[12.5px]">
                      {describeMine(r)} · asked {relativeDays(r.createdAt)}
                    </p>
                  </div>
                  <span className="border-border text-foreground rounded-md border px-2 py-0.5 font-mono text-[12px] tracking-wide uppercase tabular-nums">
                    {STATUS_LABEL[r.status]}
                  </span>
                  {r.status === "pending" && (
                    <button
                      type="button"
                      className={buttonStyles.ghost}
                      disabled={withdraw.isPending}
                      onClick={async () => {
                        try {
                          await withdraw.mutateAsync(r.id);
                          toast.success("Request withdrawn");
                        } catch (err) {
                          toast.error("Couldn't withdraw the request", getErrorMessage(err));
                        }
                      }}
                    >
                      Withdraw
                    </button>
                  )}
                  {(r.status === "rejected" ||
                    r.status === "expired" ||
                    r.status === "withdrawn") && (
                    <Link href={`/vaults/${r.vaultId}`} className={`${buttonStyles.ghost}`}>
                      Request again
                    </Link>
                  )}
                </li>
              ))}
            </ul>
            <ShowMore query={mine} />
          </>
        )}
      </div>
    </section>
  );
}

/** One line on where the caller's request stands. */
function describeMine(r: AccessRequest): string {
  switch (r.status) {
    case "pending":
      return "Waiting for an owner or admin";
    case "approved":
      // Past its end, the expiry job will soon mark it expired (Slice 3.3).
      if (r.grantExpiresAt && new Date(r.grantExpiresAt).getTime() <= Date.now()) {
        return "Access ended";
      }
      return r.grantExpiresAt
        ? `Access until ${formatDateTime(r.grantExpiresAt)}`
        : "Permanent access";
    case "rejected":
      return r.rejectionReason ? `Rejected: ${r.rejectionReason}` : "Rejected";
    case "withdrawn":
      return "You withdrew it";
    case "expired":
      return "Access ended";
  }
}
