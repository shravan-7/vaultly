"use client";

import { ScrollText } from "lucide-react";
import { EmptyState, LoadError } from "@/components/app";
import { Loading } from "@/components/app/loading";
import { ShowMore } from "@/components/app/show-more";
import { ActivityRow } from "@/components/audit/activity-row";
import { CardLink } from "@/components/dashboard/card";
import { auditLogHref } from "@/lib/audit/filters";
import { useAuditLog } from "@/lib/audit/hooks";

/** What happened in one vault, newest first. For those who can read the audit log. */
export function VaultActivity({ vaultId }: { vaultId: string }) {
  const log = useAuditLog({ vaultId });
  if (log.isPending) return <Loading className="border-border bg-card h-40 rounded-xl border" />;
  if (log.isLoadingError) {
    return <LoadError what="this vault's activity" onRetry={() => void log.refetch()} />;
  }
  const entries = log.data.pages.flatMap((p) => p.entries);
  if (entries.length === 0) {
    return (
      <EmptyState
        icon={ScrollText}
        title="Nothing yet"
        description="What people do in this vault is listed here."
      />
    );
  }
  return (
    <section aria-label="Activity">
      <ul className="border-border bg-card divide-border-subtle divide-y rounded-xl border px-4 py-1 sm:px-5">
        {entries.map((entry) => (
          <ActivityRow key={entry.id} entry={entry} />
        ))}
      </ul>
      <div className="flex flex-wrap items-center gap-4">
        <ShowMore query={log} />
        <span className="mt-4">
          <CardLink href={auditLogHref({ vaultId })}>Search it in the audit log</CardLink>
        </span>
      </div>
    </section>
  );
}
