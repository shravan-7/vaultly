"use client";

import { useDeferredValue, useEffect, useRef, useState } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Lock, Pin, Plus, Search, Vault as VaultIcon } from "lucide-react";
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
import { VaultSwatch } from "./vault-swatch";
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
    <div className="mx-auto max-w-6xl">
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
                    <Plus size={15} strokeWidth={2} aria-hidden="true" />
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
          icon={VaultIcon}
          title="No vaults yet"
          description={
            onCreate
              ? `${workspace.name} is empty. Create a vault to start storing secrets.`
              : `${workspace.name} has no vaults yet. An admin or the owner can create one.`
          }
          action={
            onCreate && (
              <button type="button" className={buttonStyles.primary} onClick={onCreate}>
                <Plus size={15} strokeWidth={2} aria-hidden="true" />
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
            size={14}
            strokeWidth={1.75}
            aria-hidden="true"
            className="text-faint pointer-events-none absolute top-1/2 left-3 -translate-y-1/2"
          />
          <input
            ref={searchRef}
            type="search"
            aria-label="Search vaults"
            placeholder="Search vaults"
            value={search}
            onChange={(event) => setSearch(event.target.value)}
            className={`${fieldStyles} pr-14 pl-9`}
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
        <div className="text-muted-foreground border-border bg-card rounded-xl border px-5 py-8 text-center text-[14px]">
          <p>No vaults match &ldquo;{deferredSearch}&rdquo;.</p>
          <button
            type="button"
            onClick={() => setSearch("")}
            className="text-sage hover:bg-sage-wash mt-3 inline-flex h-8 items-center justify-center rounded-lg px-3 text-[13px] font-medium transition-colors"
          >
            Clear search
          </button>
        </div>
      ) : (
        <ul
          aria-live="polite"
          className={`border-border bg-card divide-border-subtle divide-y overflow-hidden rounded-xl border transition-opacity ${
            isFetching && !isPending ? "opacity-60" : ""
          }`}
        >
          {vaults.map((vault) => (
            <VaultRow key={vault.id} vault={vault} />
          ))}
        </ul>
      )}
      {total > 0 && (
        <div className="flex flex-wrap items-center justify-between gap-3">
          <p aria-live="polite" className="text-faint text-[13px]">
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
  return (
    <li className="hover:bg-muted relative flex items-center gap-4 px-4 py-4 transition-colors sm:px-5">
      <VaultSwatch color={vault.color} size="lg" />
      <div className="min-w-0 flex-1">
        <Link
          href={`/vaults/${vault.id}`}
          className="text-foreground block truncate text-[14px] font-medium after:absolute after:inset-0"
        >
          {vault.name}
        </Link>
        {vault.description && (
          <p className="text-muted-foreground mt-0.5 truncate text-[13px]">{vault.description}</p>
        )}
        {vault.access === "granted" && vault.accessExpiresAt && (
          <p
            className={`mt-0.5 text-[13px] ${
              accessTone(vault.accessExpiresAt, now) === "warning"
                ? "text-warning"
                : accessTone(vault.accessExpiresAt, now) === "error"
                  ? "text-error"
                  : "text-faint"
            }`}
          >
            {accessEndsLabelPhrase(vault.accessExpiresAt, now)}
          </p>
        )}
        {/* On a phone the columns don't fit beside the name. */}
        {!locked && (
          <p className="text-faint mt-1 text-[13px] sm:hidden">
            {count(vault.secretCount ?? 0, "secret")}
            {vault.peopleCount !== undefined &&
              ` · ${count(vault.peopleCount, "person", "people")}`}
            {expiring > 0 && <span className="text-warning"> · {expiring} expiring</span>}
          </p>
        )}
      </div>
      {locked ? (
        <span className="text-faint inline-flex shrink-0 items-center gap-1.5 text-[13px]">
          <Lock size={13} strokeWidth={1.75} aria-hidden="true" />
          No access · request
        </span>
      ) : (
        <>
          {expiring > 0 && (
            <span className="max-sm:hidden">
              <Mark tone="warning">{`${expiring} expiring`}</Mark>
            </span>
          )}
          <span className="text-foreground w-20 shrink-0 text-right text-[13px] tabular-nums max-sm:hidden">
            {count(vault.secretCount ?? 0, "secret")}
          </span>
          {vault.peopleCount !== undefined && (
            <span className="text-muted-foreground w-20 shrink-0 text-right text-[13px] tabular-nums max-sm:hidden">
              {count(vault.peopleCount, "person", "people")}
            </span>
          )}
          <span className="text-faint w-36 shrink-0 text-right text-[13px] max-lg:hidden">
            {vault.changedAt ? `changed ${relativeDays(vault.changedAt)}` : ""}
          </span>
          <PinButton vault={vault} />
        </>
      )}
    </li>
  );
}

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
      className="text-faint hover:text-foreground hover:bg-background relative z-10 -mr-2 flex size-8 shrink-0 items-center justify-center rounded-lg transition-colors"
    >
      <Pin
        size={14}
        strokeWidth={1.75}
        aria-hidden="true"
        className={pinned ? "text-sage fill-current" : ""}
      />
    </button>
  );
}
