import { LoadError } from "@/components/app";
import { Loading } from "@/components/app/loading";
import { ActivityRow } from "@/components/audit/activity-row";
import { inRuns } from "@/components/audit/runs";
import { useAuditLog } from "@/lib/audit/hooks";
import { Section, MoreLink, Note, rowList } from "@/components/app/section";

/** The audit log's newest entries. Rendered only for roles with audit access,
 * so the query never fires where the API would refuse it. */
export function RecentActivity({ className }: { className?: string }) {
  const { data: auditPages, isPending, isLoadingError, refetch } = useAuditLog({});
  const recent = inRuns(auditPages?.pages[0]?.entries ?? []).slice(0, 8);
  return (
    <Section
      title="Recent activity"
      aside={<MoreLink href="/audit-log">Full audit log</MoreLink>}
      {...(className ? { className } : {})}
    >
      {isPending ? (
        <Loading className="bg-muted h-24 rounded-lg" />
      ) : isLoadingError ? (
        <LoadError what="recent activity" onRetry={() => void refetch()} />
      ) : recent.length === 0 ? (
        <Note>Nothing has happened here yet.</Note>
      ) : (
        <ul className={rowList}>
          {recent.map(({ entry, times }) => (
            <ActivityRow key={entry.id} entry={entry} times={times} />
          ))}
        </ul>
      )}
    </Section>
  );
}
