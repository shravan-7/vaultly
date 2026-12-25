"use client";

import { useDeferredValue, useEffect, useRef, useState } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { FolderLock, Lock, Pin, Plus, Search } from "lucide-react";
import {
  EmptyState,
  Kbd,
  LoadError,
  Mark,
  PageHeader,
  buttonStyles,
  fieldStyles,
  toast,
} from "@/components/app";
import { WorkspaceGate } from "@/components/app/workspace-gate";
import { accessEnds, useNow } from "@/lib/access/expiry";
import { useUrlState } from "@/hooks/use-url-state";
import { getErrorMessage } from "@/lib/api-errors";
import { count, relativeDays } from "@/lib/format";
import { can } from "@/lib/workspace/permissions";
import { usePinVault, useVaultsPages } from "@/lib/vaults/hooks";
import type { VaultSort } from "@/services/vaults";
import type { Vault, Workspace } from "@/types";
import { VaultFormDialog } from "./vault-form-dialog";
import { Loading } from "@/components/app/loading";

/**
 * VaultsView - the current workspace's vaults
 *
 * A searchable list: what each holds, who can open it, what's expiring and
 * when it last changed, with your pinned vaults first. Each row opens the vault. `?new=1` opens the
 * create dialog (the palette and the switcher link here).
 */
export function VaultsView() {
  const searchParams = useSearchParams();
  const router = useRouter();
  const [creating, setCreating] = useState(searchParams.get("new") === "1");

  // Asked for again while the page is open, from the sidebar or search.
  const asked = searchParams.get("new") === "1";
  const [wasAsked, setWasAsked] = useState(asked);
  if (asked !== wasAsked) {
    setWasAsked(asked);
    if (asked) setCreating(true);
  }

  // Retire the flag once the dialog is done, so reload and back don't reopen it.
  useEffect(() => {
    if (!creating && searchParams.get("new")) router.replace("/vaults");
  }, [creating, searchParams, router]);

  return (
    <div>
      <WorkspaceGate>
        {(workspace) => (
          <>
            <PageHeader
              title="Vaults"
              description={`Groups of secrets in ${workspace.name}. Open one to see what it holds.`}
              actions={
                can(workspace.role, "manage_vaults") ? (
                  <button
                    type="button"
                    className={buttonStyles.primary}
                    onClick={() => setCreating(true)}
                  >
                    <Plus size={17} strokeWidth={2} aria-hidden="true" />
                    New vault
                  </button>
                ) : undefined
              }
            />
            <VaultList
              workspace={workspace}
              onCreate={can(workspace.role, "manage_vaults") ? () => setCreating(true) : undefined}
            />
            <VaultFormDialog
              open={creating}
              onOpenChange={setCreating}
              onCreated={(vault) => router.push(`/vaults/${vault.id}`)}
            />
          </>
        )}
      </WorkspaceGate>
    </div>
  );
}

const SORTS: { value: VaultSort; label: string }[] = [
  { value: "name", label: "Name" },
  { value: "changed", label: "Last changed" },
  { value: "expiring", label: "Most expiring" },
  { value: "created", label: "Newest first" },
];
const parseSort = (params: URLSearchParams): VaultSort =>
  SORTS.find((o) => o.value === params.get("sort"))?.value ?? "name";
const serializeSort = (sort: VaultSort) => new URLSearchParams(sort === "name" ? {} : { sort });

function VaultList({
  workspace,
  onCreate,
}: {
  workspace: Workspace;
  onCreate: (() => void) | undefined;
}) {
  const [search, setSearch] = useState("");
  const [sort, setSort] = useUrlState(parseSort, serializeSort);
  const deferredSearch = useDeferredValue(search.trim());
  const {
    data,
    isPending,
    isFetching,
    isLoadingError,
    refetch,
    fetchNextPage,
    hasNextPage,
    isFetchingNextPage,
  } = useVaultsPages(deferredSearch, sort);
  const vaults = (data?.pages ?? []).flatMap((page) => page.vaults);
  const total = data?.pages[0]?.meta.total ?? 0;
  const searching = deferredSearch !== "";
  const searchRef = useRef<HTMLInputElement | null>(null);

  // "/" focuses the search, like the registries this page learned from.
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key !== "/" || event.ctrlKey || event.metaKey || event.altKey) return;
      const target = event.target as HTMLElement | null;
      if (target && /^(input|textarea|select)$/i.test(target.tagName)) return;
      event.preventDefault();
      searchRef.current?.focus();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  if (!isPending && !isLoadingError && vaults.length === 0 && !searching) {
    return (
      <div className="mt-8">
        <EmptyState
          icon={FolderLock}
          title="No vaults yet"
          description={
            onCreate
              ? `${workspace.name} is empty. Create a vault to start storing secrets.`
              : `${workspace.name} has no vaults yet. An admin or the owner can create one.`
          }
          action={
            onCreate && (
              <button type="button" className={buttonStyles.primary} onClick={onCreate}>
                <Plus size={17} strokeWidth={2} aria-hidden="true" />
                New vault
              </button>
            )
          }
        />
      </div>
    );
  }

  return (
    <div className="mt-8 space-y-4">
      <div className="flex flex-wrap items-center gap-3">
        <div className="relative w-full max-w-sm">
          <Search
            size={17}
            strokeWidth={1.75}
            aria-hidden="true"
            className="text-muted-foreground pointer-events-none absolute top-1/2 left-3.5 -translate-y-1/2"
          />
          <input
            ref={searchRef}
            type="search"
            aria-label="Search vaults"
            placeholder="Search vaults"
            value={search}
            onChange={(event) => setSearch(event.target.value)}
            className={`${fieldStyles} pr-14 pl-10.5`}
          />
          {/* The "/" shortcut, visible as a key cap (it also rides the aria-label above). */}
          <Kbd className="pointer-events-none absolute top-1/2 right-3 -translate-y-1/2">/</Kbd>
        </div>
        <select
          aria-label="Sort vaults"
          value={sort}
          onChange={(event) => setSort(event.target.value as VaultSort)}
          className={`${fieldStyles} w-auto!`}
        >
          {SORTS.map((o) => (
            <option key={o.value} value={o.value}>
              {o.label}
            </option>
          ))}
        </select>
      </div>

      {isPending ? (
        <Loading className="border-border bg-card h-40 rounded-xl border" />
      ) : isLoadingError ? (
        <LoadError what="vaults" onRetry={() => void refetch()} />
      ) : vaults.length === 0 ? (
        <div className="text-muted-foreground border-border bg-card rounded-xl border px-5 py-8 text-center text-base">
          <p>No vaults match &ldquo;{deferredSearch}&rdquo;.</p>
          <button
            type="button"
            onClick={() => setSearch("")}
            className="text-brand hover:bg-brand-wash mt-3 inline-flex h-8 items-center justify-center rounded-lg px-3 text-sm font-medium transition-colors"
          >
            Clear search
          </button>
        </div>
      ) : (
        <div
          className={`border-border bg-card overflow-hidden rounded-xl border transition-opacity lg:grid lg:grid-cols-[minmax(0,1fr)_repeat(3,auto)] ${
            isFetching && !isPending ? "opacity-60" : ""
          }`}
        >
          <div
            aria-hidden="true"
            className="bg-muted text-muted-foreground border-border hidden border-b text-sm font-medium lg:col-span-full lg:grid lg:grid-cols-subgrid"
          >
            <span className="py-3 pl-5">Vault</span>
            <span className="px-5 py-3">Secrets</span>
            <span className="px-5 py-3">
              {can(workspace.role, "manage_vault_access") && "Who can open it"}
            </span>
            <span className="py-3 pr-5 pl-5">Last changed</span>
          </div>
          <ul
            aria-live="polite"
            className="divide-border divide-y lg:col-span-full lg:grid lg:grid-cols-subgrid"
          >
            {vaults.map((vault) => (
              <VaultRow key={vault.id} vault={vault} />
            ))}
          </ul>
        </div>
      )}
      {total > 0 && (
        <div className="flex flex-wrap items-center justify-between gap-3">
          <p aria-live="polite" className="text-muted-foreground text-sm">
            {vaults.length} of {total} vaults
          </p>
          {hasNextPage && (
            <button
              type="button"
              onClick={() => void fetchNextPage()}
              disabled={isFetchingNextPage}
              className={buttonStyles.ghost}
            >
              {isFetchingNextPage ? "Loading…" : "Show more"}
            </button>
          )}
        </div>
      )}
    </div>
  );
}

/** A grant's end, phrased for the row: "Expires in 45 min" / "Access ended" / "Access until …". */
function accessEndsLabelPhrase(expiresAt: string, now: number): string {
  const ends = accessEnds(expiresAt, now);
  return ends.startsWith("expires") ? `E${ends.slice(1)}` : `Access ${ends}`;
}

/** Which state color the grant's end carries: warning when it counts down, error once ended. */
function accessTone(expiresAt: string, now: number): "warning" | "error" | "quiet" {
  const ends = accessEnds(expiresAt, now);
  if (ends === "ended") return "error";
  if (ends.startsWith("expires")) return "warning";
  return "quiet";
}

/**
 * One vault. What it holds, who can open it (for owners and admins) and when
 * it last changed; a time-limited grant says until when. A locked vault (no
 * access, Slice 3.1) shows its name and a lock, and leads to asking for it.
 */
function VaultRow({ vault }: { vault: Vault }) {
  const locked = vault.access === "none";
  const now = useNow();
  const expiring = vault.expiringCount ?? 0;
  const ends = vault.access === "granted" ? vault.accessExpiresAt : undefined;
  return (
    <li className="hover:bg-muted relative flex items-center gap-3 px-4 py-3.5 transition-colors lg:col-span-full lg:grid lg:grid-cols-subgrid lg:gap-0 lg:px-0">
      <div className="flex min-w-0 flex-1 items-center gap-3.5 lg:pl-5">
        <span
          aria-hidden="true"
          className="bg-muted text-muted-foreground flex size-10 shrink-0 items-center justify-center rounded-lg"
        >
          {locked ? (
            <Lock size={18} strokeWidth={1.75} />
          ) : (
            <FolderLock size={18} strokeWidth={1.75} />
          )}
        </span>
        <div className="min-w-0 flex-1">
          <div className="flex min-w-0 flex-wrap items-center gap-x-2.5 gap-y-1">
            <Link
              href={`/vaults/${vault.id}`}
              className="text-foreground truncate text-base font-semibold after:absolute after:inset-0"
            >
              {vault.name}
            </Link>
            {expiring > 0 && <Mark tone="warning">{`${expiring} expiring`}</Mark>}
          </div>
          {vault.description && (
            <p className="text-muted-foreground truncate text-sm">{vault.description}</p>
          )}
          {ends && (
            <p className={`text-sm ${ACCESS_TONE[accessTone(ends, now)]}`}>
              {accessEndsLabelPhrase(ends, now)}
            </p>
          )}
          {/* On a small screen the columns don't fit beside the name. */}
          {!locked && (
            <p className="text-muted-foreground text-sm lg:hidden">
              {count(vault.secretCount ?? 0, "secret")}
              {vault.peopleCount !== undefined &&
                ` · ${count(vault.peopleCount, "person", "people")}`}
            </p>
          )}
        </div>
      </div>
      {locked ? (
        <span className="text-muted-foreground shrink-0 text-sm lg:col-span-3 lg:px-5">
          No access · request
        </span>
      ) : (
        <>
          <span className="px-5 text-base tabular-nums max-lg:hidden">
            {vault.secretCount ?? 0}
          </span>
          <span className="text-muted-foreground px-5 text-base max-lg:hidden">
            {vault.peopleCount !== undefined && count(vault.peopleCount, "person", "people")}
          </span>
          <span className="flex items-center justify-between gap-6 lg:pr-3 lg:pl-5">
            <span className="text-muted-foreground text-base whitespace-nowrap max-lg:hidden">
              {vault.changedAt ? relativeDays(vault.changedAt) : "–"}
            </span>
            <PinButton vault={vault} />
          </span>
        </>
      )}
    </li>
  );
}

const ACCESS_TONE = {
  warning: "text-warning",
  error: "text-error",
  quiet: "text-muted-foreground",
};

/** Keeps a vault at the top of your own list. Above the row's link. */
function PinButton({ vault }: { vault: Vault }) {
  const pin = usePinVault();
  const pinned = vault.pinned === true;
  return (
    <button
      type="button"
      aria-pressed={pinned}
      aria-label={`Pin ${vault.name}`}
      title={pinned ? "Unpin" : "Pin to the top of your list"}
      disabled={pin.isPending}
      onClick={() =>
        pin.mutate(
          { id: vault.id, pinned: !pinned },
          { onError: (err) => toast.error("Couldn't change your pins", getErrorMessage(err)) },
        )
      }
      className="text-faint hover:text-foreground hover:bg-background relative z-10 flex size-10 shrink-0 items-center justify-center rounded-lg transition-colors"
    >
      <Pin
        size={17}
        strokeWidth={1.75}
        aria-hidden="true"
        className={pinned ? "text-brand fill-current" : ""}
      />
    </button>
  );
}
