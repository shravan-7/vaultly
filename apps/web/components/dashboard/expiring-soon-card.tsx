"use client";

import Link from "next/link";
import { LoadError } from "@/components/app";
import { formatDate, relativeDays } from "@/lib/format";
import { useExpiringSecrets } from "@/lib/secrets/hooks";

/**
 * ExpiringSoonCard - the next secrets to expire
 *
 * Active secrets that expire within 7 days, soonest first, across the vaults
 * the person can open (Slice 5.3).
 */
export function ExpiringSoonCard() {
  const { data, isPending, isLoadingError, refetch } = useExpiringSecrets(5);
  return (
    <section aria-labelledby="expiring-heading" className="border-border rounded-lg border">
      <h2
        id="expiring-heading"
        className="microcap border-border-subtle border-b px-4 py-3 text-[11px] sm:px-5"
      >
        Expiring soon
      </h2>
      {isPending ? (
        <div className="h-20 animate-pulse" aria-busy="true" />
      ) : isLoadingError ? (
        <div className="p-4">
          <LoadError what="expiring secrets" onRetry={() => void refetch()} />
        </div>
      ) : data.length === 0 ? (
        <p className="text-muted-foreground px-4 py-4 text-[13.5px] sm:px-5">
          Nothing expires in the next 7 days.
        </p>
      ) : (
        <ul className="divide-border-subtle divide-y">
          {data.map((s) => (
            <li
              key={s.id}
              className="flex flex-wrap items-center gap-x-4 gap-y-1 px-4 py-3 sm:px-5"
            >
              <Link
                href={`/vaults/${s.vaultId}/secrets/${s.id}`}
                className="text-foreground min-w-0 flex-1 truncate text-[14px] font-medium"
              >
                {s.label}
              </Link>
              <span className="text-faint font-mono text-[12px] tabular-nums">{s.vaultName}</span>
              <span className="text-warning font-mono text-[12px] tabular-nums">
                expires {relativeDays(s.expiresAt)} · {formatDate(s.expiresAt)}
              </span>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
