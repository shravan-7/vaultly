"use client";

import Link from "next/link";
import { CalendarClock } from "lucide-react";
import { EmptyState, LoadError, PageHeader, tabBar, tabStyle } from "@/components/app";
import { ShowMore } from "@/components/app/show-more";
import { WorkspaceGate } from "@/components/app/workspace-gate";
import { useUrlState } from "@/hooks/use-url-state";
import { formatDate, relativeDays } from "@/lib/format";
import { useSecretsByExpiry } from "@/lib/secrets/hooks";
import { secretTypeSpec } from "@/lib/secrets/types";
import { Loading } from "@/components/app/loading";

const TABS = [
  { value: "expiring", label: "Within 7 days", empty: "Nothing expires in the next 7 days" },
  { value: "expired", label: "Expired", empty: "Nothing has expired" },
] as const;

type Status = (typeof TABS)[number]["value"];
const parseStatus = (params: URLSearchParams): Status =>
  params.get("status") === "expired" ? "expired" : "expiring";
const serializeStatus = (status: Status) =>
  new URLSearchParams(status === "expired" ? { status } : {});

/** Secrets that expire soon or already have, across the vaults you can open. */
export function ExpiringView() {
  const [status, setStatus] = useUrlState(parseStatus, serializeStatus);
  return (
    <div className="mx-auto max-w-6xl">
      <PageHeader
        title="Expiring secrets"
        description="From every vault you can open, the next to expire first. Change the value where it's used, then here."
      />
      <WorkspaceGate>
        {() => (
          <>
            <div role="group" aria-label="Which" className={`${tabBar} mt-6`}>
              {TABS.map((t) => (
                <button
                  key={t.value}
                  type="button"
                  aria-pressed={status === t.value}
                  className={tabStyle(status === t.value)}
                  onClick={() => setStatus(t.value)}
                >
                  {t.label}
                </button>
              ))}
            </div>
            <ExpiringList key={status} status={status} />
          </>
        )}
      </WorkspaceGate>
    </div>
  );
}

function ExpiringList({ status }: { status: Status }) {
  const query = useSecretsByExpiry(status);
  if (query.isPending) {
    return <Loading className="border-border bg-card mt-6 h-40 rounded-xl border" />;
  }
  if (query.isLoadingError) {
    return (
      <div className="mt-6">
        <LoadError what="the secrets" onRetry={() => void query.refetch()} />
      </div>
    );
  }
  const secrets = query.data.pages.flatMap((p) => p.results);
  if (secrets.length === 0) {
    return (
      <div className="mt-6">
        <EmptyState
          icon={CalendarClock}
          title={TABS.find((t) => t.value === status)?.empty ?? ""}
          description="Set an expiry on a secret to be reminded to change it."
        />
      </div>
    );
  }
  return (
    <div className="mt-6">
      <ul
        aria-label="Expiring secrets"
        className="border-border bg-card divide-border-subtle divide-y rounded-xl border"
      >
        {secrets.map((s) => (
          <li key={s.id} className="flex flex-wrap items-center gap-x-4 gap-y-1 px-4 py-3 sm:px-5">
            <div className="min-w-0 flex-1 basis-56">
              <Link
                href={`/vaults/${s.vaultId}/secrets/${s.id}`}
                className="text-foreground block truncate text-[14px] font-medium"
              >
                {s.label}
              </Link>
              <p className="text-muted-foreground mt-0.5 truncate text-[13px]">
                {secretTypeSpec(s.type).label} in {s.vaultName}
              </p>
            </div>
            {s.expiresAt && (
              <time
                dateTime={s.expiresAt}
                title={formatDate(s.expiresAt)}
                className="text-warning font-mono text-[13px] tabular-nums"
              >
                {status === "expired" ? "expired" : "expires"} {relativeDays(s.expiresAt)}
              </time>
            )}
          </li>
        ))}
      </ul>
      <ShowMore query={query} />
    </div>
  );
}
