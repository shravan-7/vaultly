import { Link } from "@/components/link";
import { Plus } from "lucide-react";
import { LoadError, buttonStyles } from "@/components/app";
import { Loading } from "@/components/app/loading";
import { useDashboardInsights } from "@/lib/dashboard/hooks";
import type { DashboardInsights } from "@/types";
import { Section, MoreLink, Note } from "@/components/app/section";

/** The secrets opened most, as bars against the first. */
export function MostOpened({ className }: { className?: string }) {
  const { data, isLoadingError, refetch } = useDashboardInsights();
  const most = data?.mostOpened[0]?.opened ?? 1;
  return (
    <Section
      title="Most opened"
      hint="Times opened, last 30 days"
      {...(className ? { className } : {})}
    >
      {isLoadingError ? (
        <LoadError what="the most opened secrets" onRetry={() => void refetch()} />
      ) : !data ? (
        <Loading className="bg-muted h-48 rounded-lg" />
      ) : data.mostOpened.length === 0 ? (
        <Note>Nobody has opened a secret in the last 30 days.</Note>
      ) : (
        <ol className="border-border space-y-4 border-t pt-4">
          {data.mostOpened.map((s) => (
            <li key={s.id}>
              <div className="flex items-baseline justify-between gap-4 text-base">
                <span className="min-w-0 truncate">
                  <Link
                    href={`/vaults/${s.vaultId}/secrets/${s.id}`}
                    className="text-foreground font-semibold underline-offset-4 hover:underline"
                  >
                    {s.label}
                  </Link>{" "}
                  <span className="text-muted-foreground text-sm">{s.vaultName}</span>
                </span>
                <span className="text-muted-foreground tabular-nums">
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
    </Section>
  );
}

/** The vaults the most can open, with how many people and service accounts that is. */
export function VaultReach({ mayAdd }: { mayAdd: boolean }) {
  const { data, isLoadingError, refetch } = useDashboardInsights();
  return (
    <Section
      title="Vaults"
      hint={data ? reachHint(data) : "Who can open each"}
      aside={
        <div className="flex flex-wrap items-center gap-x-5 gap-y-2">
          <MoreLink href="/access">Review access</MoreLink>
          {mayAdd && (
            <Link href="/vaults?new=1" className={buttonStyles.outline}>
              <Plus size={17} strokeWidth={1.75} aria-hidden="true" />
              New vault
            </Link>
          )}
        </div>
      }
    >
      {isLoadingError ? (
        <LoadError what="who can open what" onRetry={() => void refetch()} />
      ) : !data ? (
        <Loading className="bg-muted h-48 rounded-xl" />
      ) : data.vaults.length === 0 ? (
        <Note>There are no vaults yet.</Note>
      ) : (
        <div className="relative overflow-x-auto">
          <table className="w-full text-base sm:table-fixed">
            <thead>
              <tr className="text-muted-foreground border-border border-b text-left text-sm">
                <th scope="col" className="py-2.5 pr-3 font-medium sm:w-2/5">
                  Vault
                </th>
                {["Secrets", "People", "Service accounts"].map((name) => (
                  <th key={name} scope="col" className="px-3 py-2.5 font-medium last:pr-0">
                    {name}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody className="divide-border divide-y">
              {data.vaults.map((v) => (
                <tr key={v.id}>
                  <th scope="row" className="truncate py-3.5 pr-3 text-left font-semibold">
                    <Link
                      href={`/vaults/${v.id}`}
                      className="text-foreground underline-offset-4 hover:underline"
                    >
                      {v.name}
                    </Link>
                  </th>
                  {[v.secrets, v.people, v.services].map((n, i) => (
                    <td
                      key={i}
                      className="text-muted-foreground px-3 py-3.5 tabular-nums last:pr-0"
                    >
                      {n.toLocaleString()}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </Section>
  );
}

const reachHint = ({ vaults, vaultsTotal }: DashboardInsights) =>
  vaultsTotal > vaults.length
    ? `The ${vaults.length} of ${vaultsTotal} vaults the most can open`
    : "Owners and admins open every vault";
