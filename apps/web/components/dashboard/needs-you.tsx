"use client";

import { useState } from "react";
import Link from "next/link";
import { LoadError, buttonStyles } from "@/components/app";
import { Loading } from "@/components/app/loading";
import { ApproveDialog, RejectDialog, requesterName } from "@/components/access/decide-dialogs";
import { knownSecretsHref } from "@/components/audit/known-secrets-view";
import { ExtendSecretDialog } from "@/components/secrets/extend-secret-dialog";
import { useNow } from "@/lib/access/expiry";
import { useAccessRequests } from "@/lib/access/hooks";
import { useDashboardAttention } from "@/lib/dashboard/hooks";
import { dueState } from "@/lib/dashboard/due";
import { relativeDays } from "@/lib/format";
import { useActiveShareLinks } from "@/lib/shares/hooks";
import { can } from "@/lib/workspace/permissions";
import type { AccessRequest } from "@/services/access-requests";
import type { DueSecret, Workspace } from "@/types";
import {
  Section,
  MoreLink,
  Note,
  ListRow,
  Status,
  rowList,
  compact,
} from "@/components/app/section";

/** A share link counts as "ending soon" inside this window. */
const LINK_ENDING_MS = 48 * 3_600_000;
/** How many of each kind are listed; the rest are a link away. */
const SHOWN = 4;

/**
 * NeedsYou - one list of what waits on this person, with what to do beside it
 *
 * Requests first, as someone is waiting; then secrets by date, what someone
 * who left still knows, and links about to end. What a role can't act on, it
 * isn't shown a button for.
 */
export function NeedsYou({ workspace, className }: { workspace: Workspace; className?: string }) {
  const decides = can(workspace.role, "manage_vault_access");
  const edits = can(workspace.role, "edit_secrets");
  const now = useNow();
  const attention = useDashboardAttention();
  const requests = useAccessRequests({ status: "pending" }, decides);
  const links = useActiveShareLinks(can(workspace.role, "share_secrets"));

  const waiting = decides ? (requests.data ?? []) : [];
  const ending = (links.data ?? []).filter((l) => {
    const left = new Date(l.expiresAt).getTime() - now;
    return left > 0 && left < LINK_ENDING_MS;
  });
  const due = attention.data?.due ?? [];
  const dueTotal = attention.data?.dueTotal ?? 0;
  const departures = attention.data?.departures ?? [];
  const total = waiting.length + dueTotal + departures.length + ending.length;
  const failed = [attention, ...(decides ? [requests] : []), links].filter((q) => q.isLoadingError);
  const settling = [attention, requests, links].some((q) => q.isLoading);

  return (
    <Section
      title="Needs you"
      aside={total > 0 && <Status>{total} open</Status>}
      {...(className ? { className } : {})}
    >
      {failed.length > 0 && (
        <LoadError
          what="everything that needs you"
          onRetry={() => failed.forEach((q) => void q.refetch())}
        />
      )}
      <ul aria-label="Needs you" className={rowList}>
        {waiting.slice(0, SHOWN).map((r) => (
          <RequestRow key={r.id} request={r} />
        ))}
        {waiting.length > SHOWN && (
          <li className="py-3">
            <MoreLink href="/access-requests">
              {`${waiting.length - SHOWN} more waiting for a vault`}
            </MoreLink>
          </li>
        )}
        {due.map((s) => (
          <DueRow key={s.id} secret={s} edits={edits} />
        ))}
        {dueTotal > due.length && (
          <li className="text-muted-foreground flex flex-wrap gap-x-4 gap-y-1 py-3 text-sm">
            {dueTotal - due.length} more:
            <MoreLink href="/vaults/expiring">Expiring</MoreLink>
            {can(workspace.role, "reveal_secrets") && (
              <MoreLink href="/secret-health">Overdue</MoreLink>
            )}
          </li>
        )}
        {departures.map((d) => (
          <ListRow
            key={d.userId}
            title={`${d.fullName || d.email} left ${relativeDays(d.leftAt)}`}
            detail={
              d.toChange === 1
                ? "One secret they knew still has the same value."
                : `${d.toChange} secrets they knew still have the same value.`
            }
            status={<Status tone="error">{d.toChange} to change</Status>}
            actions={
              <Link
                href={knownSecretsHref(d.userId)}
                className={`${buttonStyles.outline} ${compact}`}
              >
                See the list
              </Link>
            }
          />
        ))}
        {ending.slice(0, SHOWN).map((l) => (
          <ListRow
            key={l.id}
            title={
              <Link href={`/vaults/${l.vaultId}/secrets/${l.secretId}`}>
                Link to {l.secretLabel}
              </Link>
            }
            status={<Status tone="warning">ends {relativeDays(l.expiresAt)}</Status>}
            actions={
              <Link href="/share-links" className={`${buttonStyles.outline} ${compact}`}>
                Review
              </Link>
            }
          />
        ))}
      </ul>
      {settling && total === 0 ? (
        <Loading className="bg-muted h-24 rounded-lg" />
      ) : (
        total === 0 && failed.length === 0 && <Note>Nothing needs you right now.</Note>
      )}
    </Section>
  );
}

function RequestRow({ request: r }: { request: AccessRequest }) {
  const [deciding, setDeciding] = useState<"approve" | "reject" | null>(null);
  const asked = `asked ${relativeDays(r.createdAt)}`;
  return (
    <>
      <ListRow
        title={`${requesterName(r)} asks for ${r.vaultName}`}
        detail={r.message ? `“${r.message}”, ${asked}` : `Asked ${relativeDays(r.createdAt)}`}
        status={<Status tone="warning">waiting</Status>}
        actions={
          <>
            <button
              type="button"
              className={`${buttonStyles.primary} ${compact}`}
              aria-label={`Approve ${requesterName(r)}'s request for ${r.vaultName}`}
              onClick={() => setDeciding("approve")}
            >
              Approve
            </button>
            <button
              type="button"
              className={`${buttonStyles.outline} ${compact}`}
              aria-label={`Reject ${requesterName(r)}'s request for ${r.vaultName}`}
              onClick={() => setDeciding("reject")}
            >
              Reject
            </button>
          </>
        }
      />
      {deciding === "approve" && (
        <ApproveDialog open onOpenChange={() => setDeciding(null)} request={r} />
      )}
      {deciding === "reject" && (
        <RejectDialog open onOpenChange={() => setDeciding(null)} request={r} />
      )}
    </>
  );
}

function DueRow({ secret: s, edits }: { secret: DueSecret; edits: boolean }) {
  const [extending, setExtending] = useState(false);
  const { reason, text } = dueState(s);
  const page = `/vaults/${s.vaultId}/secrets/${s.id}`;
  return (
    <>
      <ListRow
        title={<Link href={page}>{s.label}</Link>}
        detail={s.mine ? `${s.vaultName} · you made it` : s.vaultName}
        status={<Status tone={reason === "expiring" ? "warning" : "error"}>{text}</Status>}
        actions={
          edits && (
            <>
              <Link
                href={`${page}/edit`}
                aria-label={`Change it: ${s.label}`}
                className={`${buttonStyles.outline} ${compact}`}
              >
                Change it
              </Link>
              {reason !== "overdue" && (
                <button
                  type="button"
                  aria-label={`Extend ${s.label}`}
                  className={`${buttonStyles.outline} ${compact}`}
                  onClick={() => setExtending(true)}
                >
                  Extend
                </button>
              )}
            </>
          )
        }
      />
      {extending && (
        <ExtendSecretDialog
          open
          onOpenChange={setExtending}
          secret={{ ...s, status: reason === "expired" ? "expired" : "active" }}
        />
      )}
    </>
  );
}
