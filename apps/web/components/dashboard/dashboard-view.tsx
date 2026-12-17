"use client";

import Link from "next/link";
import { Link2 } from "lucide-react";
import { LoadError } from "@/components/app";
import { WorkspaceGate } from "@/components/app/workspace-gate";
import { usePendingRequestsCount } from "@/hooks/use-pending-requests-count";
import { useNow } from "@/lib/access/expiry";
import { useAuditLog } from "@/lib/audit/hooks";
import { formatDateTime, relativeDays } from "@/lib/format";
import { useExpiringSecrets } from "@/lib/secrets/hooks";
import { useShareLinks } from "@/lib/shares/hooks";
import { can } from "@/lib/workspace/permissions";
import { useVaults } from "@/lib/vaults/hooks";
import { actionTone, describeEntry, resourceHref } from "@/components/audit/describe";
import type { AuditEntry, Workspace } from "@/types";

/**
 * DashboardView - the workspace at a glance
 *
 * Calm by construction: a count strip, the two things that actually need
 * a decision (pending requests, expiring secrets), and the newest ledger
 * entries for whoever may read them. Nothing moves, nothing is decorated —
 * if nothing needs attention, the page says so and stays quiet. Counts are
 * workspace-scoped and honest: the secrets gauge counts what this role can
 * open, and the feed only appears for roles with audit access.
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
  const decider = workspace.role === "owner" || workspace.role === "admin";
  const {
    data: vaultsData,
    isPending: vaultsPending,
    isError: vaultsError,
    refetch: refetchVaults,
  } = useVaults("");
  const vaults = vaultsData?.vaults ?? [];
  const secretCount = vaults.reduce((n, v) => n + (v.secretCount ?? 0), 0);

  const { count: pending, isPending: pendingLoading } = usePendingRequestsCount(true);
  const {
    data: shareData,
    isError: shareError,
    refetch: refetchShares,
  } = useShareLinks({ status: "active" }, 60_000);
  const activeLinks = shareData?.meta?.total ?? 0;
  const now = useNow();
  // Ending (not already past): a stale cache can hold an expired link.
  const endingLinks = (shareData?.links ?? []).filter((l) => {
    const left = new Date(l.expiresAt).getTime() - now;
    return left > 0 && left < LINK_ENDING_MS;
  });

  // A wide window keeps the count honest; the card lists the first three.
  const {
    data: expiringData,
    isPending: expiringPending,
    isError: expiringError,
    refetch: refetchExpiring,
  } = useExpiringSecrets(100, 60_000);
  const expiring = expiringData ?? [];
  const capped = expiring.length >= 100;

  const anyError = vaultsError || shareError || expiringError;
  const settled = !vaultsPending && !expiringPending && !pendingLoading && shareData !== undefined;
  const attention = pending > 0 || expiring.length > 0 || endingLinks.length > 0;

  return (
    <>
      <div className="flex flex-wrap items-start justify-between gap-x-8 gap-y-3">
        <div className="min-w-0">
          <h1 className="text-2xl font-semibold tracking-[-0.02em] text-balance sm:text-3xl">
            Dashboard
          </h1>
          <p className="text-muted-foreground mt-2.5 max-w-[52ch] text-[15px] leading-relaxed">
            {workspace.name} · quiet unless something needs you.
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
      <dl className="border-border-subtle mt-8 grid grid-cols-2 gap-y-6 border-y py-6 sm:grid-cols-3 lg:grid-cols-5">
        <Gauge label="Vaults" value={vaultsPending ? null : vaults.length} href="/vaults" />
        <Gauge label="Secrets" value={vaultsPending ? null : secretCount} href="/vaults" />
        <Gauge
          label="Pending requests"
          value={pendingLoading ? null : pending}
          warn={pending > 0}
          href="/access-requests"
        />
        <Gauge
          label="Active share links"
          value={shareData ? activeLinks : null}
          href={mayShare ? "/share-links" : undefined}
        />
        <Gauge
          label="Expiring in 7 days"
          value={expiringPending ? null : capped ? `${expiring.length}+` : expiring.length}
          warn={expiring.length > 0}
          href="/vaults"
        />
      </dl>
      {anyError && (
        <div className="mt-4">
          <LoadError
            what="the counts"
            onRetry={() => {
              void refetchVaults();
              void refetchShares();
              void refetchExpiring();
            }}
          />
        </div>
      )}

      {/* Needs attention — or the promise that nothing does. */}
      <section aria-label="Needs attention" aria-live="polite" className="mt-10">
        <h2 className="microcap text-[11px]">Needs attention</h2>
        {!settled ? (
          <p className="text-muted-foreground mt-4 text-[14px] leading-relaxed">
            Checking what needs you…
          </p>
        ) : !attention ? (
          <p className="text-muted-foreground mt-4 text-[14px] leading-relaxed">
            Nothing needs you — every secret is sealed, every grant in order.
          </p>
        ) : (
          <div className="mt-4 grid gap-4 lg:grid-cols-2">
            {pending > 0 && (
              <div className="border-border bg-card rounded-lg border p-5">
                <div className="flex items-baseline gap-2">
                  <span className="text-foreground text-[14px] font-semibold">
                    {pending === 1 ? "One access request" : `${pending} access requests`}
                  </span>
                  <span className="text-warning font-mono text-[12px] tabular-nums">waiting</span>
                </div>
                <p className="text-muted-foreground mt-2 text-[13px] leading-relaxed">
                  {decider
                    ? "A member asked for a vault — who, and for which, is in the queue with the decision."
                    : "You asked for a vault — the decision is with this workspace's owners and admins."}
                </p>
                <Link
                  href="/access-requests"
                  className="border-border text-foreground hover:bg-muted mt-4 inline-flex h-8 items-center justify-center rounded-lg border px-3 text-[12.5px] font-medium transition-colors"
                >
                  {decider ? "Open the queue" : "See my requests"}
                </Link>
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
                  <span className="text-warning font-mono text-[11px] tabular-nums">
                    inside 48 h
                  </span>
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
                      <span className="text-faint shrink-0 font-mono text-[12px] tabular-nums">
                        ends {relativeDays(l.expiresAt)}
                      </span>
                    </li>
                  ))}
                </ul>
                <Link
                  href="/share-links"
                  className="border-border text-foreground hover:bg-muted mt-4 inline-flex h-8 items-center justify-center rounded-lg border px-3 text-[12.5px] font-medium transition-colors"
                >
                  Review links
                </Link>
              </div>
            )}
            {expiring.length > 0 && (
              <section
                aria-label="Expiring soon"
                className="border-border bg-card rounded-lg border"
              >
                <div className="border-border-subtle flex items-baseline gap-2 border-b px-5 py-3.5">
                  <span className="text-foreground text-[14px] font-semibold">
                    Secrets expiring soon
                  </span>
                  <span className="text-warning font-mono text-[11px] tabular-nums">
                    inside 7 days
                  </span>
                </div>
                <ul className="divide-border-subtle divide-y">
                  {expiring.slice(0, 3).map((s) => (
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
                      <span className="text-faint font-mono text-[12px] tabular-nums">
                        {s.vaultName}
                      </span>
                      <span className="text-warning font-mono text-[12px] tabular-nums">
                        expires {relativeDays(s.expiresAt)}
                      </span>
                    </li>
                  ))}
                </ul>
                <div className="border-border-subtle flex items-center justify-between border-t px-5 py-3">
                  {expiring.length > 3 ? (
                    <span className="text-muted-foreground text-[12.5px]">
                      and {expiring.length - 3} more expiring
                      {capped ? " (past a hundred, at least)" : ""}
                    </span>
                  ) : (
                    <span />
                  )}
                  <Link
                    href="/vaults"
                    className="border-border text-foreground hover:bg-muted inline-flex h-8 items-center justify-center rounded-lg border px-3 text-[12.5px] font-medium transition-colors"
                  >
                    Open vaults
                  </Link>
                </div>
              </section>
            )}
          </div>
        )}
      </section>

      {/* The ledger's newest page — for roles allowed to read it. */}
      {mayAudit && <RecentCustody />}
    </>
  );
}

/** The ledger's newest page. Rendered only for roles with audit access,
 * so the query never fires where the API would refuse it. */
function RecentCustody() {
  const { data: auditPages, isPending, isError, refetch } = useAuditLog({});
  const recent = (auditPages?.pages[0]?.entries ?? []).slice(0, 8);

  return (
    <section aria-labelledby="custody-heading" className="mt-10">
      <div className="flex items-baseline justify-between gap-4">
        <h2 id="custody-heading" className="microcap text-[11px]">
          Recent custody
        </h2>
        <Link
          href="/audit-log"
          className="text-muted-foreground hover:text-foreground text-[12px] transition-colors"
        >
          Full audit log
        </Link>
      </div>
      <div className="border-border bg-card mt-4 overflow-hidden rounded-lg border">
        {isPending ? (
          <div className="bg-muted h-24 animate-pulse" aria-busy="true" />
        ) : isError ? (
          <div className="p-4">
            <LoadError what="recent activity" onRetry={() => refetch()} />
          </div>
        ) : recent.length === 0 ? (
          <p className="text-muted-foreground px-5 py-6 text-[13.5px]">
            Nothing recorded yet — the ledger starts with your first secret.
          </p>
        ) : (
          <ul className="divide-border-subtle divide-y">
            {recent.map((entry) => (
              <CustodyRow key={entry.id} entry={entry} />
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
  href?: string | undefined;
}) {
  const body = (
    <div className="flex flex-col">
      <dt className="microcap order-2 mt-2.5 text-[11px]">{label}</dt>
      <dd
        className={`order-1 font-mono text-4xl leading-none tracking-[-0.02em] tabular-nums ${
          warn ? "text-warning" : "text-foreground"
        } ${value == null ? "text-faint" : ""}`}
      >
        {value == null ? "—" : value}
      </dd>
    </div>
  );
  if (!href) return <div className="px-1 lg:px-2">{body}</div>;
  return (
    <Link href={href} className="hover:bg-muted block rounded-lg px-1 transition-colors lg:px-2">
      {body}
    </Link>
  );
}

function CustodyRow({ entry: e }: { entry: AuditEntry }) {
  const href = resourceHref(e);
  const tone = actionTone(e.action);
  const label = e.resourceLabel || e.resourceType;
  const detail = describeEntry(e);
  return (
    <li className="flex flex-wrap items-baseline gap-x-3 gap-y-1 px-5 py-3">
      <time
        dateTime={e.createdAt}
        className="text-faint w-40 shrink-0 font-mono text-[12px] whitespace-nowrap tabular-nums"
      >
        {formatDateTime(e.createdAt)}
      </time>
      <span className="text-foreground truncate text-[13px] font-medium">
        {e.actorEmail || "System"}
      </span>
      <span
        className={`inline-flex h-6 items-center rounded-md border px-1.5 font-mono text-[12px] tabular-nums ${
          tone === "error"
            ? "border-error/30 text-error"
            : tone === "sage"
              ? "border-sage-line text-sage"
              : tone === "lav"
                ? "border-lav/30 text-lav"
                : "border-border-subtle text-muted-foreground"
        }`}
      >
        {e.action}
      </span>
      <span className="text-muted-foreground min-w-0 flex-1 truncate text-[12.5px]">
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
