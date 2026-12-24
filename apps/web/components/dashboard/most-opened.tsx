"use client";

import Link from "next/link";
import { LoadError } from "@/components/app";
import { Loading } from "@/components/app/loading";
import { useDashboardInsights } from "@/lib/dashboard/hooks";
import type { DashboardInsights } from "@/types";
import { Card, CardLink, CardNote } from "./card";

/** The secrets opened most, as bars against the first. */
export function MostOpened({ className }: { className?: string }) {
  const { data, isLoadingError, refetch } = useDashboardInsights();
  const most = data?.mostOpened[0]?.opened ?? 1;
  return (
    <Card
      title="Most opened"
      hint="Times opened, last 30 days"
      {...(className ? { className } : {})}
    >
      {isLoadingError ? (
        <LoadError what="the most opened secrets" onRetry={() => void refetch()} />
      ) : !data ? (
        <Loading className="bg-muted h-48 rounded-lg" />
      ) : data.mostOpened.length === 0 ? (
        <CardNote>Nobody has opened a secret in the last 30 days.</CardNote>
      ) : (
        <ol className="space-y-3 pt-1">
          {data.mostOpened.map((s) => (
            <li key={s.id}>
              <div className="flex items-baseline justify-between gap-4 text-[14px]">
                <span className="min-w-0 truncate">
                  <Link
                    href={`/vaults/${s.vaultId}/secrets/${s.id}`}
                    className="text-foreground font-medium underline-offset-4 hover:underline"
                  >
                    {s.label}
                  </Link>{" "}
                  <span className="text-muted-foreground text-[13px]">{s.vaultName}</span>
                </span>
                <span className="font-mono text-[13px] tabular-nums">
                  {s.opened.toLocaleString()}
                </span>
              </div>
              <div
                aria-hidden="true"
                className="bg-bar mt-1.5 h-1.5 rounded-r-full"
                style={{ width: `max(3px, ${(s.opened / most) * 100}%)` }}
              />
            </li>
          ))}
        </ol>
      )}
    </Card>
  );
}

/** How many can open each vault, those the most can at the top. */
export function VaultReach({ className }: { className?: string }) {
  const { data, isLoadingError, refetch } = useDashboardInsights();
  return (
    <Card
      title="Who can open what"
      hint={data ? reachHint(data) : "Vaults the most people can open"}
      aside={<CardLink href="/vault-access">Review access</CardLink>}
      {...(className ? { className } : {})}
    >
      {isLoadingError ? (
        <LoadError what="who can open what" onRetry={() => void refetch()} />
      ) : !data ? (
        <Loading className="bg-muted h-48 rounded-lg" />
      ) : data.vaults.length === 0 ? (
        <CardNote>There are no vaults yet.</CardNote>
      ) : (
        <table className="w-full table-fixed text-[13px]">
          <thead>
            <tr className="text-faint border-border-subtle border-b">
              <th scope="col" className="py-2 text-left font-normal">
                Vault
              </th>
              {["People", "Services", "Secrets"].map((name) => (
                <th key={name} scope="col" className="w-17 py-2 text-right font-normal">
                  {name}
                </th>
              ))}
            </tr>
          </thead>
          <tbody className="divide-border-subtle divide-y">
            {data.vaults.map((v) => (
              <tr key={v.id}>
                <th scope="row" className="truncate py-2.5 text-left font-medium">
                  <Link
                    href={`/vaults/${v.id}`}
                    className="text-foreground underline-offset-4 hover:underline"
                  >
                    {v.name}
                  </Link>
                </th>
                {[v.people, v.services, v.secrets].map((n, i) => (
                  <td key={i} className="py-2.5 text-right font-mono tabular-nums">
                    {n.toLocaleString()}
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </Card>
  );
}

const reachHint = ({ vaults, vaultsTotal }: DashboardInsights) =>
  vaultsTotal > vaults.length
    ? `The ${vaults.length} of ${vaultsTotal} vaults the most can open`
    : "Owners and admins open every vault";
