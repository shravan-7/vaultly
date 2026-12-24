"use client";

import { ScrollText } from "lucide-react";
import { useInfiniteQuery } from "@tanstack/react-query";
import { EmptyState, buttonStyles } from "@/components/app";
import { formatDateTime } from "@/lib/format";
import { adminService, type InstanceAuditEntry } from "@/services/admin";
import { AdminLoadError } from "./admin-frame";
import { Loading } from "@/components/app/loading";

/**
 * InstanceAuditLog - what admins and the operator did to accounts
 * (Slices 7.4 and 9.3), and what the worker did to the audit log (10.4). Append-only: nobody, the database owner included,
 * can change or delete an entry.
 */

const ACTIONS: Record<string, string> = {
  "user.disabled": "disabled",
  "user.enabled": "enabled",
  "user.two_factor_reset": "reset the two-factor of",
  "user.verification_resent": "resent the verification email of",
  "user.admin_granted": "made an instance admin:",
  "user.admin_revoked": "removed the admin role of",
};

/** What the worker did to the audit log itself (Slice 10.4): no account. */
const INSTANCE_WIDE: Record<string, (metadata: Record<string, unknown>) => string> = {
  "audit_log.purged": ({ entries, before }) => {
    const n = Number(entries);
    return `${n.toLocaleString("en")} audit ${n === 1 ? "entry" : "entries"} from before ${formatDateTime(String(before))} deleted: past the retention`;
  },
  "audit_stream.enabled": () => "Audit log streaming turned on",
  "audit_stream.disabled": () => "Audit log streaming turned off",
};

export function describeInstanceEntry(e: InstanceAuditEntry): string {
  const about = INSTANCE_WIDE[e.action];
  if (about) return about(e.metadata);
  const did = ACTIONS[e.action] ?? e.action;
  return `${e.actor} ${did} ${e.targetEmail || "an account since deleted"}`;
}

export function InstanceAuditLog() {
  const {
    data,
    isPending,
    isError,
    error,
    refetch,
    fetchNextPage,
    hasNextPage,
    isFetchingNextPage,
  } = useInfiniteQuery({
    queryKey: ["admin", "audit"],
    queryFn: ({ pageParam }) => adminService.audit(pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.nextCursor ?? undefined,
  });

  if (isError)
    return (
      <AdminLoadError error={error} what="the instance audit log" onRetry={() => void refetch()} />
    );
  if (isPending) return <Loading className="bg-muted h-40 rounded-sm" />;

  const entries = data.pages.flatMap((p) => p.entries);
  if (entries.length === 0) {
    return (
      <EmptyState
        icon={ScrollText}
        title="Nothing yet"
        description="What admins and the operator do to accounts and to the audit log is recorded here, and can't be changed."
      />
    );
  }

  return (
    <section aria-labelledby="instance-audit-heading" className="space-y-4">
      <div>
        <h2 id="instance-audit-heading" className="text-foreground text-[15px] font-semibold">
          Audit log
        </h2>
        <p className="text-muted-foreground mt-1 text-[13px]">
          What admins and the operator did to accounts and to the audit log, newest first. Entries
          can&apos;t be changed or deleted.
        </p>
      </div>
      <ol
        className="border-border bg-card divide-border divide-y rounded-xl border"
        aria-label="Instance audit log"
      >
        {entries.map((e) => (
          <li
            key={e.id}
            className="flex flex-wrap items-baseline justify-between gap-x-6 gap-y-1 px-5 py-3 text-[13px]"
          >
            <span className="text-foreground min-w-0">{describeInstanceEntry(e)}</span>
            <time dateTime={e.createdAt} className="text-faint font-mono text-[13px] tabular-nums">
              {formatDateTime(e.createdAt)}
            </time>
          </li>
        ))}
      </ol>
      {hasNextPage && (
        <button
          type="button"
          className={buttonStyles.outline}
          disabled={isFetchingNextPage}
          onClick={() => void fetchNextPage()}
        >
          {isFetchingNextPage ? "Loading…" : "Load older entries"}
        </button>
      )}
    </section>
  );
}
