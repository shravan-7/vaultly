"use client";

import Link from "next/link";
import { LoadError, buttonStyles, toast } from "@/components/app";
import { Loading } from "@/components/app/loading";
import { accessEndsLabel, useNow } from "@/lib/access/expiry";
import { useAccessRequests, useWithdrawRequest } from "@/lib/access/hooks";
import { getErrorMessage } from "@/lib/api-errors";
import { relativeDays } from "@/lib/format";
import { useAllVaults } from "@/lib/vaults/hooks";
import type { Vault } from "@/types";
import {
  Section,
  MoreLink,
  Note,
  ListRow,
  Status,
  rowList,
  compact,
} from "@/components/app/section";

const SHOWN = 6;
const ENDING_MS = 3 * 86_400_000;

/** Access that ends comes first, the soonest at the top; then by name, as listed. */
const byEnd = (a: Vault, b: Vault) =>
  (a.accessExpiresAt ?? "9999").localeCompare(b.accessExpiresAt ?? "9999");

/** The vaults someone was given, until when, and those they asked for. */
export function YourAccess() {
  const vaults = useAllVaults();
  const requests = useAccessRequests({ mine: true, status: "pending" });
  const withdraw = useWithdrawRequest();
  const now = useNow();
  const mine = (vaults.data ?? []).filter((v) => v.access === "granted").sort(byEnd);
  const asked = requests.data ?? [];

  return (
    <Section title="Your access" aside={<MoreLink href="/vaults">All vaults</MoreLink>}>
      {vaults.isLoadingError || requests.isLoadingError ? (
        <LoadError
          what="your access"
          onRetry={() => {
            void vaults.refetch();
            void requests.refetch();
          }}
        />
      ) : vaults.isPending || requests.isPending ? (
        <Loading className="bg-muted h-24 rounded-lg" />
      ) : mine.length + asked.length === 0 ? (
        <Note>You can&rsquo;t open a vault yet. Open one from the list to ask for it.</Note>
      ) : (
        <ul className={rowList}>
          {asked.slice(0, SHOWN).map((r) => (
            <ListRow
              key={r.id}
              title={r.vaultName}
              detail={`Asked ${relativeDays(r.createdAt)}`}
              status={<Status tone="warning">waiting</Status>}
              actions={
                <button
                  type="button"
                  aria-label={`Withdraw the request for ${r.vaultName}`}
                  className={`${buttonStyles.ghost} ${compact}`}
                  disabled={withdraw.isPending}
                  onClick={() =>
                    withdraw.mutate(r.id, {
                      onSuccess: () => toast.success("Request withdrawn"),
                      onError: (err) =>
                        toast.error("Couldn't withdraw the request", getErrorMessage(err)),
                    })
                  }
                >
                  Withdraw
                </button>
              }
            />
          ))}
          {mine.slice(0, SHOWN).map((v) => {
            const ends = v.accessExpiresAt;
            const soon = ends !== undefined && new Date(ends).getTime() - now < ENDING_MS;
            return (
              <ListRow
                key={v.id}
                title={<Link href={`/vaults/${v.id}`}>{v.name}</Link>}
                detail={`${v.secretCount ?? 0} ${v.secretCount === 1 ? "secret" : "secrets"}`}
                status={
                  <Status tone={soon ? "warning" : "quiet"}>
                    {ends ? accessEndsLabel(ends, now) : "No end date"}
                  </Status>
                }
              />
            );
          })}
        </ul>
      )}
    </Section>
  );
}
