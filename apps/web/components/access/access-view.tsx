"use client";

import { useState } from "react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useQuery } from "@tanstack/react-query";
import { Download, KeyRound } from "lucide-react";
import {
  ConfirmDialog,
  EmptyState,
  LoadError,
  PageHeader,
  buttonStyles,
  fieldStyles,
  labelStyles,
  toast,
} from "@/components/app";
import { WorkspaceGate } from "@/components/app/workspace-gate";
import { ChangeAccessDialog } from "@/components/vaults/vault-access";
import { accessEndsLabel, useNow } from "@/lib/access/expiry";
import { useAccessOverview, useMyAccess } from "@/lib/access/review";
import { getErrorMessage } from "@/lib/api-errors";
import { formatDate } from "@/lib/format";
import { shownEmail } from "@/lib/service-accounts/identity";
import { useRevokeVaultAccess, useVaults } from "@/lib/vaults/hooks";
import { useCurrentWorkspace } from "@/lib/workspace/hooks";
import { can } from "@/lib/workspace/permissions";
import { workspaceScopedKey } from "@/lib/workspace/resolve";
import { vaultAccessService, type GrantFilters, type GrantOverview } from "@/services/vault-access";
import { workspaceService } from "@/services/workspaces";
import type { Workspace } from "@/types";

const personName = (p: { fullName: string; email: string }) => p.fullName || p.email;

type Tab = "overview" | "mine";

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
    <div className="mx-auto max-w-5xl">
      <WorkspaceGate>{(workspace) => <AccessTabs workspace={workspace} />}</WorkspaceGate>
    </div>
  );
}

function AccessTabs({ workspace }: { workspace: Workspace }) {
  const manages = can(workspace.role, "manage_vault_access");
  const [tab, setTab] = useState<Tab>(manages ? "overview" : "mine");
  const current = manages ? tab : "mine";
  return (
    <>
      <PageHeader title="Access" description={`Who can open which vaults in ${workspace.name}.`} />
      {manages && (
        <div role="tablist" aria-label="Access views" className="mt-6 flex gap-2">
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
              className={current === value ? buttonStyles.outline : buttonStyles.ghost}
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

/** Members and viewers, the people a grant can name. */
function useGrantablePeople() {
  const { current } = useCurrentWorkspace();
  const workspaceId = current?.id;
  return useQuery({
    queryKey: workspaceScopedKey(workspaceId, "members", "grantable"),
    queryFn: () => workspaceService.members(workspaceId as string, 100),
    enabled: !!workspaceId,
    select: (page) => page.members.filter((m) => m.role === "member" || m.role === "viewer"),
  });
}

function Overview({ workspace }: { workspace: Workspace }) {
  const search = useSearchParams();
  const [filters, setFilters] = useState<GrantFilters>({
    vaultId: search.get("vaultId") ?? "",
    userId: search.get("userId") ?? "",
    expiring: "",
  });
  const [page, setPage] = useState(1);
  const [exporting, setExporting] = useState(false);
  const overview = useAccessOverview(filters, page);
  const vaults = useVaults("");
  const people = useGrantablePeople();

  const set = (key: keyof GrantFilters) => (value: string) => {
    setFilters((f) => ({ ...f, [key]: value }));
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
            className={`${fieldStyles} mt-2 w-auto`}
          >
            <option value="">All vaults</option>
            {(vaults.data?.vaults ?? []).map((v) => (
              <option key={v.id} value={v.id}>
                {v.name}
              </option>
            ))}
          </select>
        </div>
        <div>
          <label htmlFor="access-person" className={labelStyles}>
            Person
          </label>
          <select
            id="access-person"
            value={filters.userId}
            onChange={(e) => set("userId")(e.target.value)}
            className={`${fieldStyles} mt-2 w-auto`}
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
          <div className="border-border h-32 animate-pulse rounded-lg border" aria-busy="true" />
        ) : overview.isError ? (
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
              className="border-border divide-border-subtle divide-y rounded-lg border"
              aria-label="Grants"
            >
              {overview.data.grants.map((g) => (
                <GrantRow key={`${g.vaultId}:${g.userId}`} grant={g} />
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

function GrantRow({ grant }: { grant: GrantOverview }) {
  const now = useNow();
  const revoke = useRevokeVaultAccess(grant.vaultId);
  const [revoking, setRevoking] = useState(false);
  const [extending, setExtending] = useState(false);
  const name = personName(grant);
  const vault = { id: grant.vaultId, name: grant.vaultName };

  const onRevoke = async () => {
    try {
      await revoke.mutateAsync(grant.userId);
      toast.success(
        "Access revoked",
        `${name} can no longer open ${grant.vaultName}. Their share links into it were revoked.`,
      );
    } catch (err) {
      toast.error("Couldn't revoke access", getErrorMessage(err));
    }
  };

  return (
    <li className="flex flex-wrap items-center gap-x-4 gap-y-1 px-5 py-3">
      <span className="min-w-0 flex-1">
        <span className="text-foreground block truncate text-[14px]">
          {name} ·{" "}
          <Link href={`/vaults/${grant.vaultId}`} className="text-sage underline">
            {grant.vaultName}
          </Link>
        </span>
        <span className="text-faint block truncate text-[12.5px]">
          {shownEmail(grant.email)} · {grant.role} · granted by {grant.grantedByEmail || "someone"}{" "}
          {formatDate(grant.grantedAt)}
          {grant.accessRequestId ? " · by request" : ""}
        </span>
      </span>
      <span className="text-muted-foreground font-mono text-[12.5px] tabular-nums">
        {grant.expiresAt ? accessEndsLabel(grant.expiresAt, now) : "Permanent"}
      </span>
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
      <ChangeAccessDialog
        grant={extending ? grant : null}
        onClose={() => setExtending(false)}
        vault={vault}
      />
      <ConfirmDialog
        open={revoking}
        onOpenChange={setRevoking}
        title={`Revoke ${name}'s access to ${grant.vaultName}?`}
        description="They won't be able to open the vault, and the share links they made into it stop working."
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
          <div className="border-border h-24 animate-pulse rounded-lg border" aria-busy="true" />
        ) : mine.isError ? (
          <LoadError what="your access" onRetry={() => void mine.refetch()} />
        ) : mine.data.fullAccess ? (
          <p className="text-muted-foreground border-border rounded-lg border px-5 py-6 text-[13.5px]">
            Your role opens every vault in this workspace.
          </p>
        ) : mine.data.grants.length === 0 ? (
          <p className="text-muted-foreground border-border rounded-lg border px-5 py-6 text-[13.5px]">
            You haven&rsquo;t been granted any vaults yet. Any locked vault shows a{" "}
            <Link href="/vaults" className="text-sage underline">
              Request access
            </Link>{" "}
            button in its page.
          </p>
        ) : (
          <ul
            className="border-border divide-border-subtle divide-y rounded-lg border"
            aria-label="Vaults you can open"
          >
            {mine.data.grants.map((g) => (
              <li key={g.vaultId} className="flex flex-wrap items-center gap-x-4 px-5 py-3">
                <Link
                  href={`/vaults/${g.vaultId}`}
                  className="text-foreground min-w-0 flex-1 truncate text-[14px] font-medium"
                >
                  {g.vaultName}
                </Link>
                <span className="text-muted-foreground font-mono text-[12.5px] tabular-nums">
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
