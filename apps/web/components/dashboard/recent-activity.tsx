"use client";

import { LoadError } from "@/components/app";
import { Loading } from "@/components/app/loading";
import { ActivityRow } from "@/components/audit/activity-row";
import { useAuditLog } from "@/lib/audit/hooks";
import { Card, CardLink, CardNote, cardList } from "./card";

/** The audit log's newest entries. Rendered only for roles with audit access,
 * so the query never fires where the API would refuse it. */
export function RecentActivity({ className }: { className?: string }) {
  const { data: auditPages, isPending, isLoadingError, refetch } = useAuditLog({});
  const recent = (auditPages?.pages[0]?.entries ?? []).slice(0, 8);
  return (
    <Card
      title="Recent activity"
      aside={<CardLink href="/audit-log">Full audit log</CardLink>}
      {...(className ? { className } : {})}
    >
      {isPending ? (
        <Loading className="bg-muted h-24 rounded-lg" />
      ) : isLoadingError ? (
        <LoadError what="recent activity" onRetry={() => void refetch()} />
      ) : recent.length === 0 ? (
        <CardNote>Nothing has happened here yet.</CardNote>
      ) : (
        <ul className={cardList}>
          {recent.map((entry) => (
            <ActivityRow key={entry.id} entry={entry} />
          ))}
        </ul>
      )}
    </Card>
  );
}
