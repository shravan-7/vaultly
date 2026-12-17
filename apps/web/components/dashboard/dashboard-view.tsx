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
  const { data: vaultsData, isPending: vaultsPending } = useVaults("");
  const vaults = vaultsData?.vaults ?? [];
  const secretCount = vaults.reduce((n, v) => n + (v.secretCount ?? 0), 0);

  const pending = usePendingRequestsCount(true);
  const { data: shareData } = useShareLinks({ status: "active" });
  const activeLinks = shareData?.meta?.total ?? 0;
  const now = useNow();
  const endingLinks = (shareData?.links ?? []).filter(
    (l) => new Date(l.expiresAt).getTime() - now < LINK_ENDING_MS,
  );

  const { data: expiringData, isPending: expiringPending } = useExpiringSecrets(4);
  const expiring = expiringData ?? [];

  const attention = pending > 0 || expiring.length > 0 || endingLinks.length > 0;

  return (
    <>
      <div className="flex flex-wrap items-start justify-between gap-x-8 gap-y-3">
        <div className="min-w-0">
          <h1 className="text-2xl font-semibold tracking-[-0.02em] text-balance sm:text-3xl">
            Overview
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
        <Gauge label="Vaults" value={vaultsPending ? null : vaults.length} />
        <Gauge label="Secrets" value={vaultsPending ? null : secretCount} />
        <Gauge
          label="Pending requests"
          value={pending}
          warn={pending > 0}
          href="/access-requests"
        />
        <Gauge
          label="Active share links"
          value={shareData ? activeLinks : null}
          href="/share-links"
        />
        <Gauge
          label="Expiring in 7 days"
          value={expiringPending ? null : expiring.length}
          warn={expiring.length > 0}
        />
      </dl>

      {/* Needs attention — or the promise that nothing does. */}
      <section aria-label="Needs attention" className="mt-10">
        <h2 className="microcap text-[10px]">Needs attention</h2>
        {!attention ? (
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
                  <span className="text-warning font-mono text-[11px] tabular-nums">waiting</span>
                </div>
                <p className="text-muted-foreground mt-2 text-[13px] leading-relaxed">
                  Someone asked for a vault and the decision is yours to make.
                </p>
                <Link
                  href="/access-requests"
                  className="text-sage hover:bg-sage-wash mt-4 inline-flex h-8 items-center rounded-lg px-3 text-[12.5px] font-medium transition-colors"
                >
                  Open the queue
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
                      <span className="text-foreground min-w-0 flex-1 truncate font-medium">
                        {l.secretLabel}
                      </span>
                      <span className="text-faint shrink-0 font-mono text-[11.5px] tabular-nums">
                        ends {relativeDays(l.expiresAt)}
                      </span>
                    </li>
                  ))}
                </ul>
                <Link
                  href="/share-links"
                  className="text-sage hover:bg-sage-wash mt-4 inline-flex h-8 items-center rounded-lg px-3 text-[12.5px] font-medium transition-colors"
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
                      <span className="text-faint font-mono text-[11.5px] tabular-nums">
                        {s.vaultName}
                      </span>
                      <span className="text-warning font-mono text-[11.5px] tabular-nums">
                        expires {relativeDays(s.expiresAt)}
                      </span>
                    </li>
                  ))}
                </ul>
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
        <h2 id="custody-heading" className="microcap text-[10px]">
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
  value: number | null;
  warn?: boolean;
  href?: string;
}) {
  const body = (
    <>
      <dd
        className={`text-3xl leading-none font-medium tracking-[-0.02em] tabular-nums ${
          warn ? "text-warning" : "text-foreground"
        } ${value == null ? "text-faint" : ""}`}
      >
        {value == null ? "—" : value}
      </dd>
      <dt className="microcap mt-2.5 text-[10px]">{label}</dt>
    </>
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
        className="text-faint w-[7.25rem] shrink-0 font-mono text-[11.5px] tabular-nums"
      >
        {formatDateTime(e.createdAt)}
      </time>
      <span className="text-foreground truncate text-[13px] font-medium">
        {e.actorEmail || "System"}
      </span>
      <span
        className={`font-mono text-[11.5px] tabular-nums ${
          tone === "error"
            ? "text-error"
            : tone === "sage"
              ? "text-sage"
              : tone === "lav"
                ? "text-lav"
                : "text-muted-foreground"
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
