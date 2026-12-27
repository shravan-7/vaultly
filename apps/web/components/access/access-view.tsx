import { useState } from "react";
import { Link } from "@/components/link";
import { ChevronRight, Download, KeyRound, UserPlus } from "lucide-react";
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
  chipStyle,
} from "@/components/app";
import { ShowMore } from "@/components/app/show-more";
import { WorkspaceGate } from "@/components/app/workspace-gate";
import { GrantDialog } from "./grant-dialog";
import { ChangeAccessDialog } from "@/components/vaults/vault-access";
import { saveFile } from "@/lib/download";
import { accessEndsLabel, useNow } from "@/lib/access/expiry";
import { useGrants, useMyAccess } from "@/lib/access/review";
import { getErrorMessage } from "@/lib/api-errors";
import { count, formatDate } from "@/lib/format";
import { useUrlState } from "@/hooks/use-url-state";
import { useGrantees } from "@/lib/service-accounts/hooks";
import { shownEmail } from "@/lib/service-accounts/identity";
import { useAllVaults, useRevokeVaultAccess } from "@/lib/vaults/hooks";
import { can } from "@/lib/workspace/permissions";
import {
  vaultAccessService,
  type GrantFilters,
  type GrantOverview,
  type GrantSort,
} from "@/services/vault-access";
import type { Workspace } from "@/types";
import { Loading } from "@/components/app/loading";
import { ThroughGroup } from "@/components/groups/through-group";
import { openVaults, revokedText } from "@/lib/access/grants";

const personName = (p: { fullName: string; email: string }) => p.fullName || p.email;

type View = GrantSort | "mine";

/** The view and what narrows it: one address, so neither drops the other. */
interface AccessState extends GrantFilters {
  view: View;
}

const parseState = (params: URLSearchParams): AccessState => {
  const view = params.get("view");
  return {
    view: view === "mine" || view === "vault" ? view : "person",
    vaultId: params.get("vaultId") ?? "",
    userId: params.get("userId") ?? "",
    expiring: params.get("expiring") === "7d" ? "7d" : "",
  };
};

function serializeState({ view, ...filters }: AccessState): URLSearchParams {
  const params = new URLSearchParams(view === "person" ? {} : { view });
  // One's own access isn't narrowed.
  if (view === "mine") return params;
  for (const [key, value] of Object.entries(filters)) if (value) params.set(key, value);
  return params;
}

/**
 * AccessView - who can open what (Slice 3.4)
 *
 * Owners and admins see it by person and by vault, each opening to its live
 * grants, filterable by vault, person and upcoming expiry. They grant, change
 * and revoke here, and export it as CSV. Everyone gets My access: the vaults
 * they can open, and until when.
 */
export function AccessView() {
  return (
    <div>
      <WorkspaceGate>{(workspace) => <AccessTabs workspace={workspace} />}</WorkspaceGate>
    </div>
  );
}

function AccessTabs({ workspace }: { workspace: Workspace }) {
  const manages = can(workspace.role, "manage_vault_access");
  const [{ view, ...filters }, setState] = useUrlState(parseState, serializeState);
  const current = manages ? view : "mine";
  return (
    <>
      <PageHeader
        title="Access"
        description={`Who can open which vaults in ${workspace.name}.`}
        actions={manages && <AccessActions filters={filters} />}
      />
      {manages && (
        <div role="tablist" aria-label="Access views" className={"mt-7 flex flex-wrap gap-2"}>
          {(
            [
              ["person", "By person"],
              ["vault", "By vault"],
              ["mine", "My access"],
            ] as const
          ).map(([value, label]) => (
            <button
              key={value}
              type="button"
              role="tab"
              aria-selected={current === value}
              className={chipStyle(current === value)}
              onClick={() => setState({ ...filters, view: value })}
            >
              {label}
            </button>
          ))}
        </div>
      )}
      {current === "mine" ? (
        <MyAccessList />
      ) : (
        <Grants
          key={current}
          workspace={workspace}
          by={current}
          filters={filters}
          setFilters={(next) => setState({ ...next, view: current })}
        />
      )}
    </>
  );
}

/** Grants access, and exports what the filters leave. */
function AccessActions({ filters }: { filters: GrantFilters }) {
  const [exporting, setExporting] = useState(false);
  const [granting, setGranting] = useState(false);

  const exportCsv = async () => {
    setExporting(true);
    try {
      const blob = await vaultAccessService.exportCsv(filters);
      saveFile(blob, `vault-access-${new Date().toISOString().slice(0, 10)}.csv`);
    } catch (err) {
      toast.error("Couldn't export", getErrorMessage(err));
    } finally {
      setExporting(false);
    }
  };

  return (
    <>
      <button
        type="button"
        className={buttonStyles.outline}
        disabled={exporting}
        onClick={() => void exportCsv()}
      >
        <Download size={17} strokeWidth={1.75} aria-hidden="true" />
        {exporting ? "Exporting…" : "Export CSV"}
      </button>
      <button type="button" className={buttonStyles.primary} onClick={() => setGranting(true)}>
        <UserPlus size={17} strokeWidth={1.75} aria-hidden="true" />
        Grant access
      </button>
      {granting && <GrantDialog onClose={() => setGranting(false)} />}
    </>
  );
}

function Grants({
  workspace,
  by,
  filters,
  setFilters,
}: {
  workspace: Workspace;
  by: GrantSort;
  filters: GrantFilters;
  setFilters: (next: GrantFilters) => void;
}) {
  const query = useGrants(filters, by);
  const vaults = useAllVaults();
  const people = useGrantees();

  const set = (key: keyof GrantFilters) => (value: string) =>
    setFilters({ ...filters, [key]: value });
  const narrowed = Object.values(filters).some(Boolean);

  const grants = query.data?.pages.flatMap((p) => p.grants) ?? [];
  const groups = groupGrants(grants, by);
  // Those who open every vault are people too; narrowed to one, they'd only be in the way.
  const full = narrowed ? [] : (query.data?.pages[0]?.fullAccess ?? []);

  return (
    <section aria-label={by === "person" ? "Access by person" : "Access by vault"} className="mt-6">
      <div className="mt-4 flex flex-wrap items-end gap-3">
        <div>
          <label htmlFor="access-vault" className={labelStyles}>
            Vault
          </label>
          <select
            id="access-vault"
            value={filters.vaultId}
            onChange={(e) => set("vaultId")(e.target.value)}
            className={`${fieldStyles} mt-3 w-auto!`}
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
            className={`${fieldStyles} mt-3 w-auto!`}
          >
            <option value="">Everyone</option>
            {(people.data ?? []).map((m) => (
              <option key={m.userId} value={m.userId}>
                {personName(m)} ({m.email})
              </option>
            ))}
          </select>
        </div>
        <label className="text-muted-foreground flex items-center gap-2 pb-2 text-sm">
          <input
            type="checkbox"
            checked={filters.expiring === "7d"}
            onChange={(e) => set("expiring")(e.target.checked ? "7d" : "")}
          />
          Expiring within 7 days
        </label>
      </div>
      <div className="mt-9">
        {query.isPending ? (
          <Loading className="border-border bg-card h-32 rounded-xl border" />
        ) : query.isLoadingError ? (
          <LoadError what="vault access" onRetry={() => void query.refetch()} />
        ) : (
          <div className="space-y-12">
            {full.length > 0 && (
              <div>
                <h2>Open every vault</h2>
                <ul
                  aria-label="Open every vault"
                  className="divide-border border-border mt-3 divide-y border-t"
                >
                  {full.map((m) => (
                    <li key={m.userId} className="py-3.5">
                      <Person name={m.fullName} email={m.email}>
                        {m.email} · {m.role}
                      </Person>
                    </li>
                  ))}
                </ul>
              </div>
            )}
            {groups.length === 0 ? (
              <EmptyState
                icon={KeyRound}
                title={narrowed ? "No grants match" : "No grants yet"}
                description={
                  narrowed
                    ? "Widen or clear what you're looking for."
                    : `Members and viewers in ${workspace.name} open the vaults they're granted. Owners and admins don't need a grant.`
                }
              />
            ) : (
              <div>
                {full.length > 0 && (
                  <h2>{by === "person" ? "Open what they're granted" : "Vaults with grants"}</h2>
                )}
                <ul
                  aria-label={by === "person" ? "People" : "Vaults"}
                  className="divide-border border-border mt-3 divide-y border-t"
                >
                  {groups.map((g) => (
                    <Group key={g.id} group={g} by={by} open={narrowed || groups.length === 1} />
                  ))}
                </ul>
                <ShowMore query={query} />
              </div>
            )}
          </div>
        )}
      </div>
    </section>
  );
}

interface GrantGroup {
  id: string;
  grants: [GrantOverview, ...GrantOverview[]];
}

/** The grants of one person, or into one vault, together. They come in that order. */
function groupGrants(grants: GrantOverview[], by: GrantSort): GrantGroup[] {
  const groups: GrantGroup[] = [];
  for (const g of grants) {
    const id = by === "person" ? g.userId : g.vaultId;
    const last = groups.at(-1);
    if (last?.id === id) last.grants.push(g);
    else groups.push({ id, grants: [g] });
  }
  return groups;
}

function Group({ group, by, open }: { group: GrantGroup; by: GrantSort; open: boolean }) {
  const [first] = group.grants;
  // Someone can have a vault twice: a grant of their own, and a group's.
  const other = new Set(group.grants.map((g) => (by === "person" ? g.vaultId : g.userId))).size;
  const name = by === "person" ? personName(first) : first.vaultName;
  return (
    <li>
      <details open={open} className="group">
        <summary className="hover:bg-muted -mx-3 flex cursor-pointer list-none items-center gap-4 rounded-lg px-3 py-3.5 transition-colors [&::-webkit-details-marker]:hidden">
          <ChevronRight
            size={17}
            strokeWidth={1.75}
            aria-hidden="true"
            className="text-faint shrink-0 transition-transform group-open:rotate-90"
          />
          <span className="min-w-0 flex-1">
            {by === "person" ? (
              <Person name={first.fullName} email={first.email}>
                {shownEmail(first.email)} · {first.role}
              </Person>
            ) : (
              <span className="text-foreground block truncate text-base font-semibold">
                {first.vaultName}
              </span>
            )}
          </span>
          <span className="text-muted-foreground shrink-0 text-sm">
            {by === "person" ? count(other, "vault") : count(other, "person", "people")}
          </span>
        </summary>
        <ul
          aria-label={`Grants: ${name}`}
          className="divide-border-subtle border-border-subtle divide-y border-t pl-8"
        >
          {group.grants.map((g) => (
            <GrantRow
              key={`${g.vaultId}:${g.userId}:${g.group?.id ?? ""}`}
              grant={g}
              name={by === "person" ? "vault" : "person"}
              groups={group.grants.flatMap((o) =>
                o.group && o.vaultId === g.vaultId && o.userId === g.userId ? [o.group.name] : [],
              )}
            />
          ))}
        </ul>
      </details>
    </li>
  );
}

/** One grant, by the side of it that isn't already said. groups are those that open the same vault to the same person. */
export function GrantRow({
  grant,
  name: naming,
  groups,
}: {
  grant: GrantOverview;
  name: "vault" | "person";
  groups: string[];
}) {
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
    <li className="flex flex-wrap items-center gap-x-4 gap-y-1 py-3.5">
      <div className="min-w-0 flex-1 basis-56">
        {naming === "vault" ? (
          <Link
            href={`/vaults/${grant.vaultId}`}
            className="text-foreground block truncate text-base font-semibold hover:underline"
          >
            {grant.vaultName}
          </Link>
        ) : (
          <p className="text-foreground truncate text-base font-semibold">{name}</p>
        )}
        <p className="text-muted-foreground truncate text-sm">
          {naming === "person" && `${shownEmail(grant.email)} · `}granted by{" "}
          {grant.grantedByEmail || "someone"} {formatDate(grant.grantedAt)}
          {grant.accessRequestId ? ", by request" : ""}
        </p>
      </div>
      <span className="text-muted-foreground text-sm tabular-nums">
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
            aria-label={`Change ${name}'s access to ${grant.vaultName}`}
          >
            Change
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
      <h2 id="my-access">My access</h2>
      <div className="mt-3">
        {mine.isPending ? (
          <Loading className="border-border bg-card h-24 rounded-xl border" />
        ) : mine.isLoadingError ? (
          <LoadError what="your access" onRetry={() => void mine.refetch()} />
        ) : mine.data.fullAccess ? (
          <p className="text-muted-foreground border-border border-t py-4 text-base">
            Your role opens every vault in this workspace.
          </p>
        ) : mine.data.grants.length === 0 ? (
          <p className="text-muted-foreground border-border border-t py-4 text-base">
            You haven&rsquo;t been granted any vaults yet. Any locked vault shows a{" "}
            <Link href="/vaults" className="text-brand underline">
              Request access
            </Link>{" "}
            button on its page.
          </p>
        ) : (
          <ul
            className="divide-border border-border divide-y border-t"
            aria-label="Vaults you can open"
          >
            {openVaults(mine.data.grants).map((g) => (
              <li key={g.vaultId} className="flex flex-wrap items-center gap-x-4 py-3.5">
                <Link
                  href={`/vaults/${g.vaultId}`}
                  className="text-foreground min-w-0 flex-1 truncate text-base font-medium"
                >
                  {g.vaultName}
                </Link>
                {g.groups.length > 0 && (
                  <span className="text-muted-foreground text-sm">
                    Through {g.groups.join(", ")}
                  </span>
                )}
                <span className="text-muted-foreground text-sm tabular-nums">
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
