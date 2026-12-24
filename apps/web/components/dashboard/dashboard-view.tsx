"use client";

import Link from "next/link";
import { Link2 } from "lucide-react";
import { LoadError } from "@/components/app";
import { WorkspaceGate } from "@/components/app/workspace-gate";
import { useDashboardSummary } from "@/lib/dashboard/hooks";
import { useNow } from "@/lib/access/expiry";
import { useAuditLog } from "@/lib/audit/hooks";
import { formatDateTime, relativeDays } from "@/lib/format";
import { useExpiringSecrets, useSecretsAtHand } from "@/lib/secrets/hooks";
import { useActiveShareLinks } from "@/lib/shares/hooks";
import { can } from "@/lib/workspace/permissions";
import { actionLabel, actionTone, describeEntry, resourceHref } from "@/components/audit/describe";
import type { AuditEntry, DashboardSummary, SecretAtHand, Workspace } from "@/types";
import { Loading } from "@/components/app/loading";
import { FirstSteps } from "./first-steps";

/**
 * DashboardView - the workspace at a glance
 *
 * Calm by construction: a count strip, the two things that actually need
 * a decision (pending requests, expiring secrets), and the newest ledger
 * entries for whoever may read them. Nothing moves, nothing is decorated —
 * if nothing needs attention, the page says so and stays quiet. One call
 * fills the counts (Slice 7.5), each under the rule of the page it links
 * to: what this person's role and vault grants let them see. The feed only
 * appears for roles with audit access.
 */

/** A share link counts as "ending soon" inside this window. */
const LINK_ENDING_MS = 48 * 3_600_000;

export function DashboardView() {
  return (
    <div className="mx-auto max-w-5xl">
      <WorkspaceGate>{(workspace) => <Overview workspace={workspace} />}</WorkspaceGate>
    </div>
  );
}

function Overview({ workspace }: { workspace: Workspace }) {
  const mayAudit = can(workspace.role, "view_audit");
  const mayShare = can(workspace.role, "share_secrets");
  // One call fills the count strip; each number follows the rule of the
  // page it links to (Slice 7.5).
  const summary = useDashboardSummary();
  const counts = summary.data;

  return (
    <>
      <div className="flex flex-wrap items-start justify-between gap-x-8 gap-y-3">
        <div className="min-w-0">
          <h1 className="text-2xl font-semibold tracking-[-0.02em] text-balance sm:text-3xl">
            Dashboard
          </h1>
          <p className="text-muted-foreground mt-2.5 max-w-[52ch] text-[15px] leading-relaxed">
            What needs you in {workspace.name}, and what happened lately.
          </p>
        </div>
        <div className="flex shrink-0 items-center gap-3">
          <Link
            href="/vaults"
            className="border-border text-foreground hover:bg-muted inline-flex h-10 items-center justify-center rounded-lg border px-4 text-[13px] font-medium transition-colors"
          >
            Open vaults
          </Link>
        </div>
      </div>

      {/* The count strip: what exists, what waits, what ends. */}
      <ul
        aria-label="Counts"
        className="border-border-subtle mt-8 grid grid-cols-2 gap-y-6 border-y py-6 sm:grid-cols-3 lg:grid-cols-5"
      >
        <Gauge label="Vaults" value={counts?.vaults ?? null} href="/vaults" />
        <Gauge label="Secrets" value={counts?.secrets ?? null} href="/vaults" />
        <Gauge
          label={counts?.requestsScope === "queue" ? "Requests to decide" : "My pending requests"}
          value={counts?.pendingRequests ?? null}
          warn={(counts?.pendingRequests ?? 0) > 0}
          href="/access-requests"
        />
        {mayShare && (
          <Gauge
            label="Active share links"
            value={counts?.activeShareLinks ?? null}
            href="/share-links"
          />
        )}
        <Gauge
          label="Expiring in 7 days"
          value={counts?.expiringSoon ?? null}
          warn={(counts?.expiringSoon ?? 0) > 0}
          href="/vaults/expiring"
        />
      </ul>
      {summary.isLoadingError && (
        <div className="mt-4">
          <LoadError what="the counts" onRetry={() => void summary.refetch()} />
        </div>
      )}

      {counts && can(workspace.role, "manage_members") && (
        <FirstSteps workspace={workspace} counts={counts} />
      )}

      <NeedsAttention counts={counts} countsFailed={summary.isLoadingError} mayShare={mayShare} />

      <AtHand />

      {/* The audit log's newest page, for roles allowed to read it. */}
      {mayAudit && <RecentActivity />}
    </>
  );
}

/**
 * The things that need a decision: requests, links about to end, secrets
 * about to expire — or the promise that nothing does. Each card loads and
 * fails on its own.
 */
function NeedsAttention({
  counts,
  countsFailed,
  mayShare,
}: {
  counts: DashboardSummary | undefined;
  countsFailed: boolean;
  mayShare: boolean;
}) {
  // Only roles that can share have links to end; a viewer's would be refused.
  const links = useActiveShareLinks(mayShare);
  const now = useNow();
  // Ending (not already past): a stale cache can hold an expired link.
  const endingLinks = (links.data ?? []).filter((l) => {
    const left = new Date(l.expiresAt).getTime() - now;
    return left > 0 && left < LINK_ENDING_MS;
  });
  const expiringCount = counts?.expiringSoon ?? 0;
  const expiring = useExpiringSecrets(3, 60_000, expiringCount > 0);

  const pending = counts?.pendingRequests ?? 0;
  const linksSettled = !mayShare || !links.isPending;
  const settled = counts !== undefined && linksSettled;
  const attention =
    pending > 0 ||
    expiringCount > 0 ||
    endingLinks.length > 0 ||
    (mayShare && links.isLoadingError);

  return (
    <section aria-label="Needs attention" aria-live="polite" className="mt-10">
      <h2 className="microcap">Needs attention</h2>
      {countsFailed && counts === undefined ? (
        <p className="text-muted-foreground mt-4 text-[14px] leading-relaxed">
          Can&apos;t tell what needs you until the counts load.
        </p>
      ) : !settled ? (
        <p className="text-muted-foreground mt-4 text-[14px] leading-relaxed">
          Checking what needs you…
        </p>
      ) : !attention ? (
        <p className="text-muted-foreground mt-4 text-[14px] leading-relaxed">
          Nothing needs you right now.
        </p>
      ) : (
        <div className="mt-4 grid gap-4 lg:grid-cols-2">
          {pending > 0 && (
            <div className="border-border bg-card rounded-lg border p-5">
              <div className="flex items-baseline gap-2">
                <span className="text-foreground text-[14px] font-semibold">
                  {pending === 1 ? "One access request" : `${pending} access requests`}
                </span>
                <span className="text-warning font-mono text-[13px] tabular-nums">waiting</span>
              </div>
              <p className="text-muted-foreground mt-2 text-[13px] leading-relaxed">
                {counts?.requestsScope === "queue"
                  ? "Someone asked for a vault. Approve or reject it in the queue."
                  : "You asked for a vault. An owner or admin will decide."}
              </p>
              <Link
                href="/access-requests"
                className="border-border text-foreground hover:bg-muted mt-4 inline-flex h-8 items-center justify-center rounded-lg border px-3 text-[13px] font-medium transition-colors"
              >
                {counts?.requestsScope === "queue" ? "Open the queue" : "See my requests"}
              </Link>
            </div>
          )}
          {mayShare && links.isLoadingError && (
            <div className="border-border bg-card rounded-lg border p-5">
              <LoadError what="share links" onRetry={() => void links.refetch()} />
            </div>
          )}
          {endingLinks.length > 0 && (
            <div className="border-border bg-card rounded-lg border p-5">
              <div className="flex items-baseline gap-2">
                <span className="text-foreground text-[14px] font-semibold">
                  {endingLinks.length === 1
                    ? "A share link ends soon"
                    : `${endingLinks.length} share links end soon`}
                </span>
                <span className="text-warning font-mono text-[13px] tabular-nums">inside 48 h</span>
              </div>
              <ul className="mt-3 space-y-2">
                {endingLinks.slice(0, 3).map((l) => (
                  <li
                    key={l.id}
                    className="text-muted-foreground flex items-baseline gap-3 text-[13px]"
                  >
                    <Link2
                      size={13}
                      strokeWidth={1.75}
                      aria-hidden="true"
                      className="text-faint relative top-0.5 shrink-0"
                    />
                    <Link
                      href={`/vaults/${l.vaultId}/secrets/${l.secretId}`}
                      className="text-foreground min-w-0 flex-1 truncate font-medium underline underline-offset-2"
                    >
                      {l.secretLabel}
                    </Link>
                    <span className="text-faint shrink-0 font-mono text-[13px] tabular-nums">
                      ends {relativeDays(l.expiresAt)}
                    </span>
                  </li>
                ))}
              </ul>
              <Link
                href="/share-links"
                className="border-border text-foreground hover:bg-muted mt-4 inline-flex h-8 items-center justify-center rounded-lg border px-3 text-[13px] font-medium transition-colors"
              >
                Review links
              </Link>
            </div>
          )}
          {expiringCount > 0 && (
            <section aria-label="Expiring soon" className="border-border bg-card rounded-lg border">
              <div className="border-border-subtle flex items-baseline gap-2 border-b px-5 py-3.5">
                <span className="text-foreground text-[14px] font-semibold">
                  Secrets expiring soon
                </span>
                <span className="text-warning font-mono text-[13px] tabular-nums">
                  inside 7 days
                </span>
              </div>
              {expiring.isPending ? (
                <Loading className="bg-muted h-20" />
              ) : expiring.isLoadingError ? (
                <div className="p-4">
                  <LoadError what="expiring secrets" onRetry={() => void expiring.refetch()} />
                </div>
              ) : (
                <ul className="divide-border-subtle divide-y">
                  {expiring.data.map((s) => (
                    <li
                      key={s.id}
                      className="flex flex-wrap items-baseline gap-x-4 gap-y-1 px-5 py-3"
                    >
                      <Link
                        href={`/vaults/${s.vaultId}/secrets/${s.id}`}
                        className="text-foreground min-w-0 flex-1 truncate text-[13.5px] font-medium"
                      >
                        {s.label}
                      </Link>
                      <span className="text-faint font-mono text-[13px] tabular-nums">
                        {s.vaultName}
                      </span>
                      <span className="text-warning font-mono text-[13px] tabular-nums">
                        expires {relativeDays(s.expiresAt)}
                      </span>
                    </li>
                  ))}
                </ul>
              )}
              <div className="border-border-subtle flex items-center justify-between border-t px-5 py-3">
                {expiringCount > 3 ? (
                  <span className="text-muted-foreground text-[13px]">
                    and {expiringCount - 3} more expiring
                  </span>
                ) : (
                  <span />
                )}
                <Link
                  href="/vaults/expiring"
                  className="border-border text-foreground hover:bg-muted inline-flex h-8 items-center justify-center rounded-lg border px-3 text-[13px] font-medium transition-colors"
                >
                  See them all
                </Link>
              </div>
            </section>
          )}
        </div>
      )}
    </section>
  );
}

/** The secrets you marked, and the ones you opened last. Nothing until there are some. */
function AtHand() {
  const { data, isLoadingError, refetch } = useSecretsAtHand();
  if (isLoadingError) {
    return (
      <div className="mt-10">
        <LoadError what="your secrets" onRetry={() => void refetch()} />
      </div>
    );
  }
  if (!data || data.favorites.length + data.recent.length === 0) return null;
  return (
    <div className="mt-10 grid items-start gap-x-4 gap-y-10 lg:grid-cols-2">
      <SecretLinks title="Favorites" secrets={data.favorites} />
      <SecretLinks title="Recently opened" secrets={data.recent} />
    </div>
  );
}

function SecretLinks({ title, secrets }: { title: string; secrets: SecretAtHand[] }) {
  if (secrets.length === 0) return null;
  return (
    <section aria-label={title} className="min-w-0">
      <h2 className="microcap">{title}</h2>
      <ul className="border-border bg-card divide-border-subtle mt-4 max-h-96 divide-y overflow-y-auto rounded-lg border">
        {secrets.map((s) => (
          <li key={s.id} className="flex items-baseline gap-4 px-5 py-3">
            <Link
              href={`/vaults/${s.vaultId}/secrets/${s.id}`}
              className="text-foreground min-w-0 flex-1 truncate text-[13.5px] font-medium"
            >
              {s.label}
            </Link>
            <span className="text-faint max-w-[45%] truncate text-[13px]">{s.vaultName}</span>
          </li>
        ))}
      </ul>
    </section>
  );
}

/** The audit log's newest page. Rendered only for roles with audit access,
 * so the query never fires where the API would refuse it. */
function RecentActivity() {
  const { data: auditPages, isPending, isLoadingError, refetch } = useAuditLog({});
  const recent = (auditPages?.pages[0]?.entries ?? []).slice(0, 8);

  return (
    <section aria-labelledby="activity-heading" className="mt-10">
      <div className="flex items-baseline justify-between gap-4">
        <h2 id="activity-heading" className="microcap">
          Recent activity
        </h2>
        <Link
          href="/audit-log"
          className="text-muted-foreground hover:text-foreground text-[13px] transition-colors"
        >
          Full audit log
        </Link>
      </div>
      <div className="border-border bg-card mt-4 overflow-hidden rounded-lg border">
        {isPending ? (
          <Loading className="bg-muted h-24" />
        ) : isLoadingError ? (
          <div className="p-4">
            <LoadError what="recent activity" onRetry={() => refetch()} />
          </div>
        ) : recent.length === 0 ? (
          <p className="text-muted-foreground px-5 py-6 text-[13.5px]">
            Nothing has happened here yet.
          </p>
        ) : (
          <ul className="divide-border-subtle divide-y">
            {recent.map((entry) => (
              <ActivityRow key={entry.id} entry={entry} />
            ))}
          </ul>
        )}
      </div>
    </section>
  );
}

function Gauge({
  label,
  value,
  warn = false,
  href,
}: {
  label: string;
  value: number | string | null;
  warn?: boolean;
  href: string;
}) {
  return (
    <li>
      <Link
        href={href}
        className="hover:bg-muted flex flex-col rounded-lg px-1 transition-colors lg:px-2"
      >
        <span className="microcap order-2 mt-2.5">{label}</span>
        <span
          className={`order-1 font-mono text-4xl leading-none tracking-[-0.02em] tabular-nums ${
            warn ? "text-warning" : "text-foreground"
          } ${value == null ? "text-faint" : ""}`}
        >
          {value == null ? "—" : value}
        </span>
      </Link>
    </li>
  );
}

function ActivityRow({ entry: e }: { entry: AuditEntry }) {
  const href = resourceHref(e);
  const tone = actionTone(e.action);
  const label = e.resourceLabel || e.resourceType;
  const detail = describeEntry(e);
  return (
    <li className="flex flex-wrap items-baseline gap-x-3 gap-y-1 px-5 py-3">
      <time
        dateTime={e.createdAt}
        className="text-faint min-w-44 shrink-0 font-mono text-[13px] whitespace-nowrap tabular-nums"
      >
        {formatDateTime(e.createdAt)}
      </time>
      <span className="text-foreground truncate text-[13px] font-medium">
        {e.actorEmail || "System"}
      </span>
      <span
        title={e.action}
        className={`inline-flex h-6 items-center rounded-md border px-1.5 text-[13px] ${
          tone === "error"
            ? "border-error/30 text-error"
            : tone === "sage"
              ? "border-sage-line text-sage"
              : tone === "lav"
                ? "border-lav/30 text-lav"
                : "border-border-subtle text-muted-foreground"
        }`}
      >
        {actionLabel(e.action)}
      </span>
      <span className="text-muted-foreground min-w-0 flex-1 truncate text-[13px]">
        {href ? (
          <Link href={href} className="text-foreground font-medium underline underline-offset-2">
            {label}
          </Link>
        ) : (
          <span className="text-foreground font-medium">{label}</span>
        )}
        {detail ? <span> · {detail}</span> : null}
      </span>
    </li>
  );
}
