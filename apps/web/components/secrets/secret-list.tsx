import { useEffect, useMemo, useRef, useState } from "react";
import { Link } from "@/components/link";
import {
  ArrowDown,
  FileUp,
  KeyRound,
  Search,
  Share2,
  SlidersHorizontal,
  Star,
  X,
} from "lucide-react";
import { When } from "@/components/app/when";
import { EmptyState, Kbd, LoadError, buttonStyles, fieldStyles } from "@/components/app";
import { useShortcut } from "@/hooks/use-shortcut";
import { useUrlState } from "@/hooks/use-url-state";
import { relativeDays } from "@/lib/format";
import {
  STATUS_FILTERS,
  hasFilters,
  parseListState,
  serializeListState,
  toggle,
  NO_FILTERS,
  type SecretFilters,
  type SecretSort,
} from "@/lib/secrets/filters";
import { useSecrets, useWorkspaceTags, type ListedSecret } from "@/lib/secrets/hooks";
import { SECRET_TYPES, secretTypeSpec } from "@/lib/secrets/types";
import { useAllVaults, useSidebarVaults } from "@/lib/vaults/hooks";
import { useCan } from "@/lib/workspace/permissions";
import { ENVIRONMENT_TAGS, type Secret, type Vault } from "@/types";
import { AskSecretButton } from "@/components/shares/ask-secret-dialog";
import { ShareDialog } from "@/components/shares/share-dialog";
import { useShareLinksEnabled } from "@/lib/shares/hooks";
import { EnvBadge, StatusBadge, TagChip } from "./badges";
import { BulkBar } from "./bulk-bar";
import { CopySecret } from "./copy-secret";
import { FavoriteButton } from "./favorite-button";
import { NewSecret } from "./new-secret";
import { SaveFilterButton, SavedFiltersMenu } from "./saved-filters";
import { Loading } from "@/components/app/loading";

/**
 * SecretList - the secrets of one vault, or of every vault you can open
 *
 * Metadata only. Without a vault each row says which one it's in, and the
 * list can be narrowed to one vault or to your favorites; changing several at
 * once needs a vault, since the API does it a vault at a time.
 *
 * Search plus multi-select type, environment and status filters and tags
 * (matching all or any), every active filter a removable chip. Filters live
 * in the URL, so they survive a reload and can be shared. The list pages by
 * cursor and loads more as it scrolls; "/" focuses the search box. Values
 * never appear here; each row opens the secret, where they can be revealed.
 */
const SEARCH_DEBOUNCE_MS = 250;

export function SecretList({ vault }: { vault?: Vault }) {
  const [state, setState] = useUrlState(parseListState, serializeListState);
  const { filters, sort } = state;
  const setFilters = (next: SecretFilters) => setState({ ...state, filters: next });
  // Open from the start when the URL already carries filters (a reload, a shared link).
  const [panelOpen, setPanelOpen] = useState(() => hasFilters(filters));
  const allowed = useCan();
  const canCreate = allowed("edit_secrets");
  const canSelect = canCreate || allowed("trash_secrets");
  const [ticked, setTicked] = useState<ReadonlySet<string>>(() => new Set());
  const searchRef = useRef<HTMLInputElement>(null);

  // The search box types ahead of the URL, which follows once typing pauses.
  const [typed, setTyped] = useState(filters.q);
  const [pushed, setPushed] = useState(filters.q.trim());
  const [lastQ, setLastQ] = useState(filters.q);
  if (filters.q !== lastQ) {
    // The URL changed. If it's what we just pushed, the box already shows it
    // (and more, if typing went on meanwhile); otherwise it came from
    // elsewhere (back button, a chip removed): follow it.
    setLastQ(filters.q);
    if (filters.q.trim() !== pushed) {
      setTyped(filters.q);
      setPushed(filters.q.trim());
    }
  }
  useEffect(() => {
    if (typed.trim() === filters.q.trim()) return;
    const timer = setTimeout(() => {
      setPushed(typed.trim());
      setState({ ...state, filters: { ...state.filters, q: typed } });
    }, SEARCH_DEBOUNCE_MS);
    return () => clearTimeout(timer);
  }, [typed, filters.q, state, setState]);

  // "/" focuses the search box, as long as nothing else is being typed in.
  useShortcut("/", () => searchRef.current?.focus());

  const {
    data,
    isPending,
    isLoadingError,
    refetch,
    hasNextPage,
    isFetchingNextPage,
    fetchNextPage,
  } = useSecrets(vault?.id ?? null, state);
  // An edit between pages can repeat a secret across them: show each once.
  const secrets = useMemo(() => {
    const seen = new Set<string>();
    return (data?.pages ?? [])
      .flatMap((page) => page.secrets)
      .filter((s) => !seen.has(s.id) && !!seen.add(s.id));
  }, [data]);
  // Only what's on screen: one a filter has hidden since isn't changed unseen.
  const selected = secrets.filter((s) => ticked.has(s.id));
  const tick = (ids: string[], on: boolean) => {
    const next = new Set(selected.map((s) => s.id));
    for (const id of ids) {
      if (on) next.add(id);
      else next.delete(id);
    }
    setTicked(next);
  };
  const filtered = hasFilters(filters) || state.vaultId !== "" || state.favorites;
  const newButton = canCreate && <NewSecret vault={vault} />;

  // A heading sorts by its column, each the one way that's useful.
  // Without a search, last changed is what "" means.
  const heading = (label: string, column: SecretSort) => {
    const by = column === "updated" && !filters.q.trim() ? "" : column;
    const chosen = sort === by;
    return (
      <button
        type="button"
        aria-pressed={chosen}
        aria-label={`Sort by ${label.toLowerCase()}`}
        onClick={() => setState({ ...state, sort: by })}
        className={`hover:text-foreground inline-flex items-center gap-1 ${chosen ? "text-foreground" : ""}`}
      >
        {label}
        {chosen && <ArrowDown size={13} strokeWidth={2} aria-hidden="true" />}
      </button>
    );
  };

  // Load the next page when the end of the list scrolls into view.
  const sentinel = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const el = sentinel.current;
    if (!el || !hasNextPage || isFetchingNextPage) return;
    const observer = new IntersectionObserver((entries) => {
      if (entries.some((e) => e.isIntersecting)) void fetchNextPage();
    });
    observer.observe(el);
    return () => observer.disconnect();
  }, [hasNextPage, isFetchingNextPage, fetchNextPage, secrets.length]);

  const clearFilters = () => {
    setTyped("");
    setPushed("");
    setState({ ...state, filters: NO_FILTERS, vaultId: "", favorites: false });
  };

  // Every active filter as a removable chip (the "active filters" bar).
  const activeFilters: { key: string; label: string; clear: () => void }[] = [
    ...(filters.q.trim()
      ? [
          {
            key: "q",
            label: `“${filters.q.trim()}”`,
            clear: () => {
              setTyped("");
              setPushed("");
              setFilters({ ...filters, q: "" });
            },
          },
        ]
      : []),
    ...filters.types.map((t) => ({
      key: `type:${t}`,
      label: secretTypeSpec(t).label,
      clear: () => setFilters({ ...filters, types: filters.types.filter((x) => x !== t) }),
    })),
    ...filters.environments.map((e) => ({
      key: `env:${e}`,
      label: ENVIRONMENT_TAGS.find((x) => x.value === e)?.label ?? e,
      clear: () =>
        setFilters({ ...filters, environments: filters.environments.filter((x) => x !== e) }),
    })),
    ...filters.statuses.map((st) => ({
      key: `status:${st}`,
      label: STATUS_FILTERS.find((x) => x.value === st)?.label ?? st,
      clear: () => setFilters({ ...filters, statuses: filters.statuses.filter((x) => x !== st) }),
    })),
    ...filters.tags.map((tag) => ({
      key: `tag:${tag}`,
      label: `#${tag}`,
      clear: () => setFilters({ ...filters, tags: filters.tags.filter((t) => t !== tag) }),
    })),
  ];
  const addTag = (tag: string) =>
    !filters.tags.includes(tag) && setFilters({ ...filters, tags: [...filters.tags, tag] });

  const noVaults = useSidebarVaults().data?.total === 0;

  if (!isPending && !isLoadingError && secrets.length === 0 && !filtered) {
    return (
      <EmptyState
        icon={KeyRound}
        title="No secrets yet"
        description={
          vault
            ? "Secrets you store in this vault are encrypted at rest and only decrypted when you reveal them."
            : noVaults
              ? "Secrets are kept in vaults. Make a vault first, then store a secret in it."
              : "Secrets from every vault you can open are listed here."
        }
        action={
          canCreate && (
            <span className="flex flex-wrap justify-center gap-3">
              {newButton}
              {!vault && noVaults && (
                <Link href="/vaults" className={buttonStyles.primary}>
                  Go to vaults
                </Link>
              )}
              {vault && (
                <Link href={`/vaults/${vault.id}/import`} className={buttonStyles.outline}>
                  <FileUp size={17} strokeWidth={1.75} aria-hidden="true" />
                  Import
                </Link>
              )}
              {vault && <AskSecretButton vault={vault} />}
            </span>
          )
        }
      />
    );
  }

  return (
    <section aria-label="Secrets" className="space-y-4">
      <div className="flex flex-wrap items-center gap-3">
        <div className="relative min-w-56 flex-1">
          <Search
            size={17}
            strokeWidth={1.75}
            aria-hidden="true"
            className="text-muted-foreground pointer-events-none absolute top-1/2 left-3.5 -translate-y-1/2"
          />
          <input
            ref={searchRef}
            type="search"
            aria-label="Search secrets"
            aria-keyshortcuts="/"
            placeholder={vault ? `Search in ${vault.name}` : "Search every vault you can open"}
            value={typed}
            onChange={(event) => setTyped(event.target.value)}
            className={`${fieldStyles} pr-14 pl-10.5`}
          />
          {/* The "/" shortcut, visible as a key cap (it also rides aria-keyshortcuts above). */}
          <Kbd className="pointer-events-none absolute top-1/2 right-3 -translate-y-1/2">/</Kbd>
        </div>
        <button
          type="button"
          className={buttonStyles.outline}
          aria-expanded={panelOpen}
          aria-controls="secret-filters"
          onClick={() => setPanelOpen(!panelOpen)}
        >
          <SlidersHorizontal size={17} strokeWidth={1.75} aria-hidden="true" />
          Filters
          {activeFilters.length > 0 && (
            <span className="text-sm tabular-nums">({activeFilters.length})</span>
          )}
        </button>
        <select
          aria-label="Sort secrets"
          value={sort}
          onChange={(event) => setState({ ...state, sort: event.target.value as SecretSort })}
          className={`${fieldStyles} w-auto!`}
        >
          <option value="">{filters.q.trim() ? "Best match" : "Last updated"}</option>
          {filters.q.trim() && <option value="updated">Last updated</option>}
          <option value="name">Name</option>
          <option value="expiry">Next to expire</option>
        </select>
        {vault ? (
          <SavedFiltersMenu
            vaultId={vault.id}
            onApply={(applied) => {
              setTyped(applied.q);
              setPushed(applied.q.trim());
              setFilters(applied);
              setPanelOpen(true);
            }}
          />
        ) : (
          <>
            <VaultFilter
              value={state.vaultId}
              onChange={(vaultId) => setState({ ...state, vaultId })}
            />
            <button
              type="button"
              aria-pressed={state.favorites}
              className={buttonStyles.outline}
              onClick={() => setState({ ...state, favorites: !state.favorites })}
            >
              <Star
                size={17}
                strokeWidth={1.75}
                aria-hidden="true"
                className={state.favorites ? "text-brand fill-current" : ""}
              />
              Favorites
            </button>
          </>
        )}
      </div>

      {panelOpen && <FilterPanel filters={filters} onChange={setFilters} />}

      {activeFilters.length > 0 && (
        <div className="flex flex-wrap items-center gap-2" aria-label="Active filters">
          <span className="microcap">Filters</span>
          {activeFilters.map((f) => (
            <button
              key={f.key}
              type="button"
              onClick={f.clear}
              className="border-border text-foreground inline-flex h-11 items-center gap-1.5 rounded-lg border px-3 text-sm lg:h-9"
              aria-label={`Remove filter ${f.label}`}
            >
              {f.label}
              <X size={13} strokeWidth={2} aria-hidden="true" />
            </button>
          ))}
          <button type="button" className={`${buttonStyles.ghost} text-sm`} onClick={clearFilters}>
            Clear all
          </button>
          {vault && <SaveFilterButton vaultId={vault.id} filters={filters} />}
        </div>
      )}

      {isPending ? (
        <Loading className="border-border bg-card h-40 rounded-xl border" />
      ) : isLoadingError ? (
        <LoadError what="secrets" onRetry={() => void refetch()} />
      ) : secrets.length === 0 ? (
        <div className="border-border bg-card flex flex-wrap items-center justify-between gap-3 rounded-xl border px-5 py-6">
          <p className="text-muted-foreground text-base">No secrets match these filters.</p>
          <button type="button" className={buttonStyles.ghost} onClick={clearFilters}>
            Clear filters
          </button>
        </div>
      ) : (
        <>
          {selected.length > 0 && (
            <BulkBar vault={vault} selected={selected} onDone={(ids) => tick(ids, false)} />
          )}
          <div className="border-border bg-card overflow-hidden rounded-xl border xl:grid xl:grid-cols-[minmax(0,2.3fr)_minmax(0,1.6fr)_minmax(0,1.1fr)_auto_auto]">
            <div
              className={`bg-muted text-muted-foreground border-border border-b text-sm font-medium xl:col-span-full xl:grid xl:grid-cols-subgrid ${canSelect ? "" : "max-xl:hidden"}`}
            >
              <div className="flex items-center gap-3.5 py-3 pr-3 pl-4 sm:pl-5">
                {canSelect && (
                  <label className="flex w-fit items-center gap-3.5">
                    <input
                      type="checkbox"
                      aria-label="Select all shown"
                      checked={selected.length === secrets.length}
                      ref={(el) => {
                        if (el)
                          el.indeterminate =
                            selected.length > 0 && selected.length < secrets.length;
                      }}
                      onChange={(event) =>
                        tick(
                          secrets.map((s) => s.id),
                          event.target.checked,
                        )
                      }
                    />
                    <span aria-hidden="true" className="xl:hidden">
                      Select all shown
                    </span>
                  </label>
                )}
                <span className="max-xl:hidden">{heading("Name", "name")}</span>
              </div>
              <span aria-hidden="true" className="px-3 py-3 max-xl:hidden">
                Tags
              </span>
              <span className="px-3 py-3 max-xl:hidden">{heading("Expiry", "expiry")}</span>
              <span className="px-3 py-3 max-xl:hidden">{heading("Changed", "updated")}</span>
            </div>
            <ul className="divide-border divide-y xl:col-span-full xl:grid xl:grid-cols-subgrid">
              {secrets.map((secret) => (
                <SecretRow
                  key={secret.id}
                  secret={secret}
                  onTag={addTag}
                  {...(canSelect && {
                    ticked: ticked.has(secret.id),
                    onTick: (on: boolean) => tick([secret.id], on),
                  })}
                />
              ))}
            </ul>
          </div>
        </>
      )}
      {hasNextPage && (
        <div ref={sentinel} className="flex justify-center py-2">
          <button
            type="button"
            className={buttonStyles.ghost}
            disabled={isFetchingNextPage}
            onClick={() => void fetchNextPage()}
          >
            {isFetchingNextPage ? "Loading…" : "Load more"}
          </button>
        </div>
      )}
    </section>
  );
}

/**
 * One secret: columns where they fit, and under its name where they don't.
 * The name's link covers the row; what else can be pressed lies above it.
 */
function SecretRow({
  secret,
  ticked = false,
  onTick,
  onTag,
}: {
  secret: ListedSecret;
  ticked?: boolean;
  /** Absent where secrets can't be selected. */
  onTick?: (on: boolean) => void;
  onTag: (tag: string) => void;
}) {
  const spec = secretTypeSpec(secret.type);
  const Icon = spec.icon;
  const expires = secret.expiresAt && secret.status !== "trashed" ? secret.expiresAt : null;
  const warn = secret.expiringSoon || secret.status === "expired";
  return (
    <li className="hover:bg-muted relative grid grid-cols-[minmax(0,1fr)_auto] items-center py-3 transition-colors xl:col-span-full xl:grid-cols-subgrid">
      <div className="flex min-w-0 items-center gap-3.5 pr-3 pl-4 sm:pl-5">
        {onTick && (
          <label className="relative z-10 -m-2.5 flex p-2.5">
            <input
              type="checkbox"
              aria-label={`Select ${secret.label}`}
              checked={ticked}
              onChange={(event) => onTick(event.target.checked)}
            />
          </label>
        )}
        <span
          aria-hidden="true"
          className="bg-muted text-muted-foreground flex size-10 shrink-0 items-center justify-center rounded-lg max-sm:hidden"
        >
          <Icon size={18} strokeWidth={1.75} />
        </span>
        <div className="min-w-0 flex-1">
          <div className="flex min-w-0 items-center gap-2">
            <Link
              href={`/vaults/${secret.vaultId}/secrets/${secret.id}`}
              title={secret.label}
              className="text-foreground line-clamp-2 text-base font-semibold break-words after:absolute after:inset-0"
            >
              {secret.label}
            </Link>
            <StatusBadge status={secret.status} />
          </div>
          <p className="text-muted-foreground truncate text-sm">
            {spec.label}
            {secret.vaultName && ` in ${secret.vaultName}`}
          </p>
        </div>
      </div>
      <div
        className={`order-1 col-span-full flex flex-wrap items-center gap-x-3 gap-y-1.5 pr-4 empty:hidden xl:order-none xl:contents ${
          onTick ? "pl-[46px] sm:pl-[104px]" : "pl-4 sm:pl-[74px]"
        }`}
      >
        <span className="flex flex-wrap items-center gap-1.5 empty:hidden max-xl:mt-1.5 xl:px-3 xl:empty:flex">
          <EnvBadge env={secret.environmentTag} />
          {secret.tags.map((tag) => (
            <span key={tag} className="relative z-10 inline-flex">
              <TagChip tag={tag} onClick={() => onTag(tag)} />
            </span>
          ))}
        </span>
        <span
          className={`text-sm empty:hidden max-xl:mt-1.5 xl:px-3 xl:empty:block ${warn ? "text-warning" : "text-muted-foreground"}`}
        >
          {expires &&
            `${secret.status === "expired" ? "expired" : "expires"} ${relativeDays(expires)}`}
        </span>
        <span className="text-muted-foreground text-sm whitespace-nowrap max-xl:hidden xl:px-3">
          <When at={secret.updatedAt} />
        </span>
      </div>
      <div className="relative z-10 flex justify-end pr-2 sm:pr-3">
        {secret.status !== "trashed" && (
          <>
            <RowActions secret={secret} />
            {/* On a phone the name needs the room; the star is on the secret's page. */}
            <span className="max-sm:hidden">
              <FavoriteButton secretId={secret.id} label={secret.label} />
            </span>
          </>
        )}
      </div>
    </li>
  );
}

/** Copy its values or share the secret, without opening its page. */
function RowActions({ secret }: { secret: Secret }) {
  const allowed = useCan();
  const sharingOn = useShareLinksEnabled();
  const [sharing, setSharing] = useState(false);
  const shares = allowed("share_secrets") && sharingOn;
  return (
    <>
      {allowed("reveal_secrets") && <CopySecret secret={secret} className="hover:bg-background" />}
      {shares && secret.status !== "active" && (
        // Its place, so the buttons stay in line down the list.
        <span className="size-11 shrink-0 max-sm:hidden lg:size-10" />
      )}
      {secret.status === "active" && shares && (
        <button
          type="button"
          aria-label={`Share ${secret.label}`}
          title="Share"
          onClick={() => setSharing(true)}
          className="text-muted-foreground hover:text-foreground hover:bg-background flex size-11 shrink-0 items-center justify-center rounded-lg transition-colors max-sm:hidden lg:size-10"
        >
          <Share2 size={17} strokeWidth={1.75} aria-hidden="true" />
        </button>
      )}
      {sharing && (
        <ShareDialog vaultId={secret.vaultId} secret={secret} open onOpenChange={setSharing} />
      )}
    </>
  );
}

/** One vault, or all of them. Only those you can open. */
function VaultFilter({ value, onChange }: { value: string; onChange: (vaultId: string) => void }) {
  const { data: vaults = [] } = useAllVaults();
  return (
    <select
      aria-label="Vault"
      value={value}
      onChange={(event) => onChange(event.target.value)}
      className={`${fieldStyles} w-auto! max-w-52`}
    >
      <option value="">All vaults</option>
      {vaults
        .filter((v) => v.access !== "none" || v.id === value)
        .map((v) => (
          <option key={v.id} value={v.id}>
            {v.name}
          </option>
        ))}
    </select>
  );
}

/** Multi-select filters: checkboxes for type, environment and status, tags. */
function FilterPanel({
  filters,
  onChange,
}: {
  filters: SecretFilters;
  onChange: (next: SecretFilters) => void;
}) {
  const { data: workspaceTags } = useWorkspaceTags();
  // Tags in use, plus any already chosen (from a shared link) that aren't.
  const tagChoices = useMemo(
    () => [...new Set([...(workspaceTags ?? []).map((t) => t.tag), ...filters.tags])],
    [workspaceTags, filters.tags],
  );
  return (
    <div
      id="secret-filters"
      role="group"
      aria-label="Filters"
      className="border-border bg-card grid gap-5 rounded-xl border p-4 sm:grid-cols-3 sm:p-5"
    >
      <CheckGroup
        legend="Type"
        options={SECRET_TYPES.map((t) => ({ value: t.type, label: t.label }))}
        selected={filters.types}
        onToggle={(v) => onChange({ ...filters, types: toggle(filters.types, v) })}
      />
      <CheckGroup
        legend="Environment"
        options={ENVIRONMENT_TAGS}
        selected={filters.environments}
        onToggle={(v) => onChange({ ...filters, environments: toggle(filters.environments, v) })}
      />
      <CheckGroup
        legend="Status"
        options={STATUS_FILTERS}
        selected={filters.statuses}
        onToggle={(v) => onChange({ ...filters, statuses: toggle(filters.statuses, v) })}
      />
      <fieldset className="sm:col-span-3">
        <legend className="microcap">Tags</legend>
        {tagChoices.length === 0 ? (
          <p className="text-muted-foreground mt-2 text-sm">No tags in use yet.</p>
        ) : (
          <div className="mt-2 flex flex-wrap items-center gap-1.5">
            {tagChoices.map((tag) => (
              <button
                key={tag}
                type="button"
                aria-pressed={filters.tags.includes(tag)}
                onClick={() => onChange({ ...filters, tags: toggle(filters.tags, tag) })}
                className={`inline-flex h-11 items-center rounded-lg border px-3 text-sm transition-colors lg:h-9 ${
                  filters.tags.includes(tag)
                    ? "border-brand-line bg-brand-wash text-brand"
                    : "border-border text-muted-foreground"
                }`}
              >
                #{tag}
              </button>
            ))}
          </div>
        )}
        <div role="radiogroup" aria-label="Tag match" className="mt-3 flex gap-4 text-sm">
          {(["all", "any"] as const).map((m) => (
            <label key={m} className="text-muted-foreground flex items-center gap-2">
              <input
                type="radio"
                name="tag-match"
                checked={filters.tagMatch === m}
                onChange={() => onChange({ ...filters, tagMatch: m })}
              />
              {m === "all" ? "Match all tags" : "Match any tag"}
            </label>
          ))}
        </div>
      </fieldset>
    </div>
  );
}

function CheckGroup<T extends string>({
  legend,
  options,
  selected,
  onToggle,
}: {
  legend: string;
  options: readonly { value: T; label: string }[];
  selected: T[];
  onToggle: (value: T) => void;
}) {
  return (
    <fieldset>
      <legend className="microcap">{legend}</legend>
      <div className="mt-2.5 space-y-2">
        {options.map((o) => (
          <label key={o.value} className="text-foreground flex items-center gap-2.5 text-base">
            <input
              type="checkbox"
              checked={selected.includes(o.value)}
              onChange={() => onToggle(o.value)}
            />
            {o.label}
          </label>
        ))}
      </div>
    </fieldset>
  );
}
