"use client";

import { useState } from "react";
import Link from "next/link";
import { Download, KeyRound } from "lucide-react";
import {
  ConfirmDialog,
  EmptyState,
  LoadError,
  PageHeader,
  Person,
  buttonStyles,
  fieldStyles,
  labelStyles,
  toast,
  tabBar,
  tabStyle,
} from "@/components/app";
import { WorkspaceGate } from "@/components/app/workspace-gate";
import { ChangeAccessDialog } from "@/components/vaults/vault-access";
import { accessEndsLabel, useNow } from "@/lib/access/expiry";
import { useAccessOverview, useMyAccess } from "@/lib/access/review";
import { getErrorMessage } from "@/lib/api-errors";
import { formatDate } from "@/lib/format";
import { useUrlState } from "@/hooks/use-url-state";
import { useGrantees } from "@/lib/service-accounts/hooks";
import { shownEmail } from "@/lib/service-accounts/identity";
import { useAllVaults, useRevokeVaultAccess } from "@/lib/vaults/hooks";
import { can } from "@/lib/workspace/permissions";
import { vaultAccessService, type GrantFilters, type GrantOverview } from "@/services/vault-access";
import type { Workspace } from "@/types";
import { Loading } from "@/components/app/loading";
import { ThroughGroup } from "@/components/groups/through-group";
import { openVaults, revokedText } from "@/lib/access/grants";

const personName = (p: { fullName: string; email: string }) => p.fullName || p.email;

type Tab = "overview" | "mine";

const parseTab = (params: URLSearchParams): Tab =>
  params.get("view") === "mine" ? "mine" : "overview";
const serializeTab = (tab: Tab) => new URLSearchParams(tab === "mine" ? { view: "mine" } : {});

/**
 * AccessView - who can open what (Slice 3.4)
 *
 * Owners and admins get the Overview: everyone who opens every vault by
 * role, then every live grant, filterable by vault, person and upcoming
 * expiry, with Extend and Revoke inline and a CSV export. Everyone gets My
 * access: the vaults they can open, and until when.
 */
export function AccessView() {
  return (
    <div className="mx-auto max-w-6xl">
      <WorkspaceGate>{(workspace) => <AccessTabs workspace={workspace} />}</WorkspaceGate>
    </div>
  );
}

function AccessTabs({ workspace }: { workspace: Workspace }) {
  const manages = can(workspace.role, "manage_vault_access");
  const [tab, setTab] = useUrlState(parseTab, serializeTab);
  const current = manages ? tab : "mine";
  return (
    <>
      <PageHeader title="Access" description={`Who can open which vaults in ${workspace.name}.`} />
      {manages && (
        <div role="tablist" aria-label="Access views" className={`${tabBar} mt-6`}>
          {(
            [
              ["overview", "Overview"],
              ["mine", "My access"],
            ] as const
          ).map(([value, label]) => (
            <button
              key={value}
              type="button"
              role="tab"
              aria-selected={current === value}
              className={tabStyle(current === value)}
              onClick={() => setTab(value)}
            >
              {label}
            </button>
          ))}
        </div>
      )}
      {current === "overview" ? <Overview workspace={workspace} /> : <MyAccessList />}
    </>
  );
}

const parseGrantFilters = (params: URLSearchParams): GrantFilters => ({
  vaultId: params.get("vaultId") ?? "",
  userId: params.get("userId") ?? "",
  expiring: params.get("expiring") === "7d" ? "7d" : "",
});

function serializeGrantFilters(f: GrantFilters): URLSearchParams {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(f)) if (value) params.set(key, value);
  return params;
}

function Overview({ workspace }: { workspace: Workspace }) {
  const [filters, setFilters] = useUrlState(parseGrantFilters, serializeGrantFilters);
  const [page, setPage] = useState(1);
  const [exporting, setExporting] = useState(false);
  const overview = useAccessOverview(filters, page);
  const vaults = useAllVaults();
  const people = useGrantees();

  const set = (key: keyof GrantFilters) => (value: string) => {
    setFilters({ ...filters, [key]: value });
    setPage(1);
  };

  const exportCsv = async () => {
    setExporting(true);
    try {
      const blob = await vaultAccessService.exportCsv(filters);
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `vault-access-${new Date().toISOString().slice(0, 10)}.csv`;
      a.click();
      URL.revokeObjectURL(url);
    } catch (err) {
      toast.error("Couldn't export", getErrorMessage(err));
    } finally {
      setExporting(false);
    }
  };

  const total = overview.data?.meta.total ?? 0;
  const perPage = overview.data?.meta.perPage ?? 50;
  const pages = Math.max(1, Math.ceil(total / perPage));
  // Revoking the last grant on the last page leaves that page empty: step
  // back to the new last page.
  if (overview.data && page > pages) setPage(pages);

  return (
    <section aria-labelledby="access-overview" className="mt-6">
      <h2 id="access-overview" className="sr-only">
        Overview
      </h2>
      {overview.data && overview.data.fullAccess.length > 0 && (
        <p className="text-muted-foreground text-[13px]">
          <span className="text-foreground">Every vault:</span>{" "}
          {overview.data.fullAccess.map((m) => `${personName(m)} (${m.role})`).join(", ")}
        </p>
      )}
      <div className="mt-4 flex flex-wrap items-end gap-3">
        <div>
          <label htmlFor="access-vault" className={labelStyles}>
            Vault
          </label>
          <select
            id="access-vault"
            value={filters.vaultId}
            onChange={(e) => set("vaultId")(e.target.value)}
            className={`${fieldStyles} mt-2 w-auto!`}
          >
            <option value="">All vaults</option>
            {(vaults.data ?? []).map((v) => (
              <option key={v.id} value={v.id}>
                {v.name}
              </option>
            ))}
          </select>
        </div>
        <div>
          <label htmlFor="access-person" className={labelStyles}>
            Who
          </label>
          <select
            id="access-person"
            value={filters.userId}
            onChange={(e) => set("userId")(e.target.value)}
            className={`${fieldStyles} mt-2 w-auto!`}
          >
            <option value="">Everyone</option>
            {(people.data ?? []).map((m) => (
              <option key={m.userId} value={m.userId}>
                {personName(m)} ({m.email})
              </option>
            ))}
          </select>
        </div>
        <label className="text-muted-foreground flex items-center gap-2 pb-2 text-[13px]">
          <input
            type="checkbox"
            checked={filters.expiring === "7d"}
            onChange={(e) => set("expiring")(e.target.checked ? "7d" : "")}
          />
          Expiring within 7 days
        </label>
        <button
          type="button"
          className={`${buttonStyles.outline} ml-auto`}
          disabled={exporting}
          onClick={() => void exportCsv()}
        >
          <Download size={14} strokeWidth={1.75} aria-hidden="true" />
          {exporting ? "Exporting…" : "Export CSV"}
        </button>
      </div>
      <div className="mt-4">
        {overview.isPending ? (
          <Loading className="border-border bg-card h-32 rounded-xl border" />
        ) : overview.isLoadingError ? (
          <LoadError what="vault access" onRetry={() => void overview.refetch()} />
        ) : overview.data.grants.length === 0 ? (
          <EmptyState
            icon={KeyRound}
            title="No grants match"
            description={`Grants in ${workspace.name} open vaults for members and viewers — owners and admins don't need one. None match these filters.`}
          />
        ) : (
          <>
            <ul
              className="border-border bg-card divide-border-subtle divide-y rounded-xl border"
              aria-label="Grants"
            >
              {overview.data.grants.map((g) => (
                <GrantRow
                  key={`${g.vaultId}:${g.userId}:${g.group?.id ?? ""}`}
                  grant={g}
                  groups={overview.data.grants.flatMap((o) =>
                    o.group && o.vaultId === g.vaultId && o.userId === g.userId
                      ? [o.group.name]
                      : [],
                  )}
                />
              ))}
            </ul>
            {pages > 1 && (
              <div className="mt-3 flex items-center justify-end gap-3 text-[13px]">
                <button
                  type="button"
                  className={buttonStyles.ghost}
                  disabled={page <= 1}
                  onClick={() => setPage((p) => p - 1)}
                >
                  Previous
                </button>
                <span className="text-muted-foreground font-mono tabular-nums">
                  {page} / {pages}
                </span>
                <button
                  type="button"
                  className={buttonStyles.ghost}
                  disabled={page >= pages}
                  onClick={() => setPage((p) => p + 1)}
                >
                  Next
                </button>
              </div>
            )}
          </>
        )}
      </div>
    </section>
  );
}

/** groups are those that open the same vault to the same person. */
function GrantRow({ grant, groups }: { grant: GrantOverview; groups: string[] }) {
  const now = useNow();
  const revoke = useRevokeVaultAccess(grant.vaultId);
  const [revoking, setRevoking] = useState(false);
  const [extending, setExtending] = useState(false);
  const name = personName(grant);
  const vault = { id: grant.vaultId, name: grant.vaultName };

  const onRevoke = async () => {
    try {
      await revoke.mutateAsync(grant.userId);
      toast.success("Access revoked", revokedText(name, grant.vaultName, groups));
    } catch (err) {
      toast.error("Couldn't revoke access", getErrorMessage(err));
    }
  };

  return (
    <li className="flex flex-wrap items-center gap-x-4 gap-y-1 px-5 py-3">
      <div className="min-w-0 flex-1 basis-64">
        <Person
          name={grant.fullName}
          email={grant.email}
          marks={
            <Link
              href={`/vaults/${grant.vaultId}`}
              className="text-sage shrink-0 text-[14px] underline underline-offset-4 hover:no-underline"
            >
              {grant.vaultName}
            </Link>
          }
        >
          {shownEmail(grant.email)} · {grant.role} · granted by {grant.grantedByEmail || "someone"}{" "}
          {formatDate(grant.grantedAt)}
          {grant.accessRequestId ? " · by request" : ""}
        </Person>
      </div>
      <span className="text-muted-foreground font-mono text-[13px] tabular-nums">
        {grant.expiresAt ? accessEndsLabel(grant.expiresAt, now) : "Permanent"}
      </span>
      {grant.group ? (
        <ThroughGroup group={grant.group} />
      ) : (
        <>
          <button
            type="button"
            className={buttonStyles.ghost}
            onClick={() => setExtending(true)}
            aria-label={`Extend ${name}'s access to ${grant.vaultName}`}
          >
            Extend
          </button>
          <button
            type="button"
            className={buttonStyles.ghost}
            onClick={() => setRevoking(true)}
            aria-label={`Revoke ${name}'s access to ${grant.vaultName}`}
          >
            Revoke
          </button>
        </>
      )}
      <ChangeAccessDialog
        grant={extending ? grant : null}
        onClose={() => setExtending(false)}
        vault={vault}
      />
      <ConfirmDialog
        open={revoking}
        onOpenChange={setRevoking}
        title={`Revoke ${name}'s access to ${grant.vaultName}?`}
        description="They won't be able to open the vault, and the share links they made into it stop working, unless a group they're in opens it."
        confirmLabel="Revoke access"
        onConfirm={onRevoke}
      />
    </li>
  );
}

function MyAccessList() {
  const mine = useMyAccess();
  const now = useNow();
  return (
    <section aria-labelledby="my-access" className="mt-6">
      <h2 id="my-access" className="text-foreground text-[15px] font-semibold">
        My access
      </h2>
      <div className="mt-3">
        {mine.isPending ? (
          <Loading className="border-border bg-card h-24 rounded-xl border" />
        ) : mine.isLoadingError ? (
          <LoadError what="your access" onRetry={() => void mine.refetch()} />
        ) : mine.data.fullAccess ? (
          <p className="text-muted-foreground border-border bg-card rounded-xl border px-5 py-6 text-[13.5px]">
            Your role opens every vault in this workspace.
          </p>
        ) : mine.data.grants.length === 0 ? (
          <p className="text-muted-foreground border-border bg-card rounded-xl border px-5 py-6 text-[13.5px]">
            You haven&rsquo;t been granted any vaults yet. Any locked vault shows a{" "}
            <Link href="/vaults" className="text-sage underline">
              Request access
            </Link>{" "}
            button in its page.
          </p>
        ) : (
          <ul
            className="border-border bg-card divide-border-subtle divide-y rounded-xl border"
            aria-label="Vaults you can open"
          >
            {openVaults(mine.data.grants).map((g) => (
              <li key={g.vaultId} className="flex flex-wrap items-center gap-x-4 px-5 py-3">
                <Link
                  href={`/vaults/${g.vaultId}`}
                  className="text-foreground min-w-0 flex-1 truncate text-[14px] font-medium"
                >
                  {g.vaultName}
                </Link>
                {g.groups.length > 0 && (
                  <span className="text-faint text-[13px]">Through {g.groups.join(", ")}</span>
                )}
                <span className="text-muted-foreground font-mono text-[13px] tabular-nums">
                  {g.expiresAt ? accessEndsLabel(g.expiresAt, now) : "Permanent"}
                </span>
              </li>
            ))}
          </ul>
        )}
      </div>
    </section>
  );
}
