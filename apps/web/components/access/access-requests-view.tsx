"use client";

import { useState } from "react";
import Link from "next/link";
import { Inbox } from "lucide-react";
import {
  EmptyState,
  LoadError,
  PageHeader,
  Person,
  buttonStyles,
  toast,
  Mark,
} from "@/components/app";
import { ShowMore } from "@/components/app/show-more";
import { WorkspaceGate } from "@/components/app/workspace-gate";
import { getErrorMessage } from "@/lib/api-errors";
import { useAccessRequests, useWithdrawRequest } from "@/lib/access/hooks";
import { useNameOf, withEmail } from "@/lib/audit/hooks";
import { formatDate, formatDateTime, relativeDays } from "@/lib/format";
import { can } from "@/lib/workspace/permissions";
import type { AccessRequest, AccessRequestStatus } from "@/services/access-requests";
import type { Workspace } from "@/types";
import { Loading } from "@/components/app/loading";
import { ApproveDialog, RejectDialog, requesterName } from "./decide-dialogs";

/**
 * AccessRequestsView - asking for vaults, and deciding (Slice 3.2)
 *
 * Owners and admins see the pending queue first and approve (for a set
 * time, or permanently) or reject (with a reason the requester sees).
 * Everyone sees their own requests and where they stand.
 */
export function AccessRequestsView() {
  return (
    <div className="mx-auto max-w-6xl">
      <WorkspaceGate>
        {(workspace) => (
          <>
            <PageHeader
              title="Access requests"
              description={`Asking for vaults in ${workspace.name}, and the decisions.`}
            />
            {can(workspace.role, "manage_vault_access") && <RequestQueue workspace={workspace} />}
            <MyRequests />
            {can(workspace.role, "manage_vault_access") && <Decisions />}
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
          <Loading className="border-border bg-card h-24 rounded-xl border" />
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
              className="border-border bg-card divide-border-subtle divide-y rounded-xl border"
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
      <div className="min-w-0 flex-1 basis-56">
        <Person
          name={requesterName(r)}
          email={r.requesterEmail}
          marks={
            <span className="text-muted-foreground truncate text-[14px]">
              asks for <span className="text-foreground font-medium">{r.vaultName}</span>
            </span>
          }
        >
          {r.requesterEmail} · {relativeDays(r.createdAt)}
        </Person>
        {r.message && (
          <p className="text-foreground mt-2 pl-11 text-[13px] whitespace-pre-line">
            “{r.message}”
          </p>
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

/** What the owner and admins decided: who, when and why. */
function Decisions() {
  const decided = useAccessRequests({ decided: true, perPage: 20 });
  const nameOf = useNameOf();
  if (decided.isPending || (decided.data && decided.data.length === 0)) return null;
  return (
    <section aria-labelledby="decisions" className="mt-10">
      <h2 id="decisions" className="text-foreground text-[15px] font-semibold">
        Decisions
      </h2>
      <div className="mt-3">
        {decided.isLoadingError ? (
          <LoadError what="the decisions" onRetry={() => void decided.refetch()} />
        ) : (
          <>
            <ul
              className="border-border bg-card divide-border-subtle divide-y rounded-xl border"
              aria-label="Decisions"
            >
              {decided.data?.map((r) => (
                <li key={r.id} className="flex flex-wrap items-center gap-x-4 gap-y-2 px-5 py-3">
                  <div className="min-w-0 flex-1 basis-56">
                    <p className="text-foreground text-[14px]">
                      <span className="font-medium">{requesterName(r)}</span>{" "}
                      <span className="text-muted-foreground">asked for</span>{" "}
                      <span className="font-medium">{r.vaultName}</span>
                    </p>
                    <p className="text-muted-foreground mt-0.5 text-[13px]">
                      {STATUS_LABEL[r.status === "rejected" ? "rejected" : "approved"]} by{" "}
                      {withEmail(
                        nameOf(r.reviewedBy, r.reviewerEmail || "someone"),
                        r.reviewerEmail ?? "",
                      )}
                      {r.reviewedAt && `, ${formatDate(r.reviewedAt)}`}
                      {r.rejectionReason && `: “${r.rejectionReason}”`}
                      {r.status === "approved" &&
                        (r.grantExpiresAt
                          ? `, until ${formatDateTime(r.grantExpiresAt)}`
                          : ", for good")}
                    </p>
                  </div>
                  <StatusMark status={r.status} />
                </li>
              ))}
            </ul>
            <ShowMore query={decided} />
          </>
        )}
      </div>
    </section>
  );
}

function StatusMark({ status }: { status: AccessRequestStatus }) {
  return (
    <Mark tone={status === "approved" ? "sage" : status === "rejected" ? "error" : "quiet"}>
      {STATUS_LABEL[status]}
    </Mark>
  );
}

const STATUS_LABEL: Record<AccessRequestStatus, string> = {
  pending: "Pending",
  approved: "Approved",
  rejected: "Rejected",
  withdrawn: "Withdrawn",
  expired: "Ended",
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
          <Loading className="border-border bg-card h-24 rounded-xl border" />
        ) : mine.isLoadingError ? (
          <LoadError what="your requests" onRetry={() => void mine.refetch()} />
        ) : mine.data.length === 0 ? (
          <p className="text-muted-foreground border-border bg-card rounded-xl border px-5 py-6 text-[13.5px]">
            You haven&rsquo;t asked for any vaults yet. Any locked vault shows a{" "}
            <Link href="/vaults" className="text-sage underline">
              Request access
            </Link>{" "}
            button in its page.
          </p>
        ) : (
          <>
            <ul
              className="border-border bg-card divide-border-subtle divide-y rounded-xl border"
              aria-label="My requests"
            >
              {mine.data.map((r) => (
                <li key={r.id} className="flex flex-wrap items-center gap-x-4 gap-y-2 px-5 py-3">
                  <div className="min-w-0 flex-1">
                    <p className="text-foreground text-[14px] font-medium">{r.vaultName}</p>
                    <p className="text-faint mt-0.5 text-[13px]">
                      {describeMine(r)} · asked {relativeDays(r.createdAt)}
                    </p>
                  </div>
                  <StatusMark status={r.status} />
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
