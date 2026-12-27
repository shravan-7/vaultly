import { useEffect, useMemo, useRef, useState } from "react";
import { Link } from "@/components/link";
import { Download, ScrollText, SlidersHorizontal, X } from "lucide-react";
import {
  EmptyState,
  LoadError,
  PageHeader,
  buttonStyles,
  chipStyle,
  fieldStyles,
  labelStyles,
  toast,
} from "@/components/app";
import { NoPermission } from "@/components/app/no-permission";
import { WorkspaceGate } from "@/components/app/workspace-gate";
import { saveFile } from "@/lib/download";
import { getErrorMessage } from "@/lib/api-errors";
import {
  NO_AUDIT_FILTERS,
  parseAuditFilters,
  serializeAuditFilters,
  type AuditFilterState,
} from "@/lib/audit/filters";
import { shownEmail } from "@/lib/service-accounts/identity";
import { useAuditActors, useAuditLog, useNameOf, withEmail } from "@/lib/audit/hooks";
import { useUrlState } from "@/hooks/use-url-state";
import { useNow } from "@/lib/access/expiry";
import { useAllVaults } from "@/lib/vaults/hooks";
import { formatDay, formatTime, toDateInput } from "@/lib/format";
import { can } from "@/lib/workspace/permissions";
import { auditService, type AuditFilters } from "@/services/audit";
import { AUDIT_ACTIONS, AUDIT_RESOURCE_TYPES, type AuditEntry } from "@/types";
import { actionLabel } from "./describe";
import { EntryDialog } from "./entry-dialog";
import { EntryText } from "./entry-text";
import { KINDS, sentence } from "./sentence";
import { Loading } from "@/components/app/loading";
import { knownSecretsHref } from "./known-secrets-view";

/**
 * AuditLogView - the workspace's append-only record
 *
 * Every recorded event as a sentence, newest first, under its day; choosing
 * one shows all that was recorded. Filters by person, vault, action, kind and
 * dates, or follows one thing; exports what is filtered as CSV. Rows are never edited
 * (the database refuses), so nothing here offers to.
 */
export function AuditLogView() {
  return (
    <div>
      <WorkspaceGate>
        {(workspace) =>
          can(workspace.role, "view_audit") ? (
            <Log />
          ) : (
            <NoPermission page what="The audit log" who="admins and the owner" />
          )
        }
      </WorkspaceGate>
    </div>
  );
}

/** Local calendar days → the API's [from, to) instants. */
function toApiFilters(f: AuditFilterState): AuditFilters {
  const startOf = (date: string) => new Date(`${date}T00:00:00`);
  const next = (date: string) => {
    const d = startOf(date);
    d.setDate(d.getDate() + 1);
    return d;
  };
  return {
    actorId: f.actorId || undefined,
    action: f.action || undefined,
    resourceType: f.resourceType || undefined,
    vaultId: f.vaultId || undefined,
    resourceId: f.itemId || undefined,
    subjectId: f.subjectId || undefined,
    from: f.fromDate ? startOf(f.fromDate).toISOString() : undefined,
    to: f.toDate ? next(f.toDate).toISOString() : undefined,
  };
}

function Log() {
  const [filters, setFilters] = useUrlState(parseAuditFilters, serializeAuditFilters);
  const apiFilters = useMemo(() => toApiFilters(filters), [filters]);
  const log = useAuditLog(apiFilters);
  const { data: actors } = useAuditActors();
  const [exporting, setExporting] = useState(false);
  const [choosing, setChoosing] = useState(
    () => !!(filters.actorId || filters.vaultId || filters.action || filters.resourceType),
  );
  const sentinel = useRef<HTMLDivElement>(null);

  const entries = log.data?.pages.flatMap((p) => p.entries) ?? [];
  const filtered = Object.values(filters).some(Boolean);
  const { hasNextPage, isFetchingNextPage, fetchNextPage } = log;

  // Infinite scroll: fetch the next page as the end of the list nears.
  useEffect(() => {
    const el = sentinel.current;
    if (!el || !hasNextPage) return;
    const observer = new IntersectionObserver(
      (items) => {
        if (items.some((i) => i.isIntersecting) && !isFetchingNextPage) void fetchNextPage();
      },
      { rootMargin: "400px" },
    );
    observer.observe(el);
    return () => observer.disconnect();
  }, [hasNextPage, isFetchingNextPage, fetchNextPage]);

  const nameOf = useNameOf();
  const now = useNow();
  const { data: vaults } = useAllVaults();
  const [opened, setOpened] = useState<AuditEntry | null>(null);

  const set = (key: keyof AuditFilterState) => (value: string) =>
    setFilters({ ...filters, [key]: value });

  const exportCsv = async () => {
    setExporting(true);
    try {
      const blob = await auditService.exportCsv(apiFilters);
      saveFile(blob, `audit-log-${new Date().toISOString().slice(0, 10)}.csv`);
    } catch (err) {
      toast.error("Export failed", getErrorMessage(err));
    } finally {
      setExporting(false);
    }
  };

  return (
    <>
      <PageHeader
        title="Audit log"
        description="Every opening and every change in this workspace, newest first. Nobody can edit or remove an entry; whoever runs this Vaultly may let old ones expire."
        actions={
          <>
            <Link
              href={filters.actorId ? knownSecretsHref(filters.actorId) : "/audit-log/known"}
              className={buttonStyles.outline}
            >
              What someone knows
            </Link>
            <button
              type="button"
              className={buttonStyles.outline}
              onClick={() => void exportCsv()}
              disabled={exporting}
            >
              <Download size={17} strokeWidth={1.75} aria-hidden="true" />
              {exporting ? "Exporting…" : "Export CSV"}
            </button>
          </>
        }
      />

      <div className="mt-6 flex flex-wrap items-center gap-2">
        <div role="group" aria-label="Period" className="flex flex-wrap gap-2">
          {PERIODS.map(({ label, days }) => {
            const [from, to] = period(days, now);
            const chosen = filters.fromDate === from && filters.toDate === to;
            return (
              <button
                key={label}
                type="button"
                aria-pressed={chosen}
                className={chipStyle(chosen)}
                onClick={() =>
                  setFilters({
                    ...filters,
                    fromDate: chosen ? "" : from,
                    toDate: chosen ? "" : to,
                  })
                }
              >
                {label}
              </button>
            );
          })}
        </div>
        {filters.itemId && (
          <button type="button" className={chipStyle(true)} onClick={() => set("itemId")("")}>
            Only{" "}
            {entries.find((e) => e.resourceId === filters.itemId)?.resourceLabel || "one thing"}
            <X size={15} strokeWidth={2} aria-label="Stop" />
          </button>
        )}
        {filters.subjectId && (
          <button type="button" className={chipStyle(true)} onClick={() => set("subjectId")("")}>
            About{" "}
            {nameOf(
              filters.subjectId,
              entries.find((e) => e.resourceId === filters.subjectId)?.resourceLabel ?? "someone",
            )}
            <X size={15} strokeWidth={2} aria-label="Stop" />
          </button>
        )}
        {filtered && (
          <button
            type="button"
            className={buttonStyles.ghost}
            onClick={() => setFilters(NO_AUDIT_FILTERS)}
          >
            <X size={17} strokeWidth={1.75} aria-hidden="true" />
            Clear
          </button>
        )}
      </div>

      <button
        type="button"
        className={`${buttonStyles.outline} mt-3 sm:hidden`}
        aria-expanded={choosing}
        aria-controls="audit-filters"
        onClick={() => setChoosing(!choosing)}
      >
        <SlidersHorizontal size={17} strokeWidth={1.75} aria-hidden="true" />
        Filters
      </button>
      {/* On a phone the log comes first, and these when they're asked for. */}
      <fieldset
        id="audit-filters"
        className={`mt-4 grid-cols-2 gap-3 sm:grid lg:grid-cols-6 lg:items-end ${choosing ? "grid" : "hidden"}`}
      >
        <legend className="sr-only">Filters</legend>
        <Filter label="Who" id="f-actor">
          <select
            id="f-actor"
            value={filters.actorId}
            onChange={(e) => set("actorId")(e.target.value)}
            className={fieldStyles}
          >
            <option value="">Anyone</option>
            {(actors ?? []).map((a) => (
              <option key={a.id} value={a.id}>
                {withEmail(nameOf(a.id, a.email), a.email)}
              </option>
            ))}
          </select>
        </Filter>
        <Filter label="Vault" id="f-vault">
          <select
            id="f-vault"
            value={filters.vaultId}
            onChange={(e) => set("vaultId")(e.target.value)}
            className={fieldStyles}
          >
            <option value="">Any vault</option>
            {(vaults ?? []).map((v) => (
              <option key={v.id} value={v.id}>
                {v.name}
              </option>
            ))}
            {filters.vaultId && !(vaults ?? []).some((v) => v.id === filters.vaultId) && (
              <option value={filters.vaultId}>A deleted vault</option>
            )}
          </select>
        </Filter>
        <Filter label="Action" id="f-action">
          <select
            id="f-action"
            value={filters.action}
            onChange={(e) => set("action")(e.target.value)}
            className={fieldStyles}
          >
            <option value="">Any action</option>
            {AUDIT_ACTIONS.map((g) => (
              <optgroup key={g.group} label={g.group}>
                {g.actions.map((a) => (
                  <option key={a} value={a}>
                    {actionLabel(a)}
                  </option>
                ))}
              </optgroup>
            ))}
          </select>
        </Filter>
        <Filter label="Kind" id="f-resource">
          <select
            id="f-resource"
            value={filters.resourceType}
            onChange={(e) => set("resourceType")(e.target.value)}
            className={fieldStyles}
          >
            <option value="">Any</option>
            {AUDIT_RESOURCE_TYPES.map((t) => (
              <option key={t} value={t}>
                {KINDS[t]}
              </option>
            ))}
          </select>
        </Filter>
        <Filter label="From" id="f-from">
          <input
            id="f-from"
            type="date"
            value={filters.fromDate}
            max={filters.toDate || undefined}
            onChange={(e) => set("fromDate")(e.target.value)}
            className={fieldStyles}
          />
        </Filter>
        <Filter label="To" id="f-to">
          <input
            id="f-to"
            type="date"
            value={filters.toDate}
            min={filters.fromDate || undefined}
            onChange={(e) => set("toDate")(e.target.value)}
            className={fieldStyles}
          />
        </Filter>
      </fieldset>

      <div className="mt-9">
        {log.isPending ? (
          <Loading className="border-border bg-card h-64 rounded-xl border" />
        ) : log.isLoadingError ? (
          <LoadError what="the audit log" onRetry={() => void log.refetch()} />
        ) : entries.length === 0 ? (
          <EmptyState
            icon={ScrollText}
            title={filtered ? "No entries match" : "Nothing recorded yet"}
            description={
              filtered
                ? "Widen the filters or clear them to see everything."
                : "Entries appear here as soon as anyone stores, opens or changes something."
            }
          />
        ) : (
          <div role="region" aria-label="Audit log entries" className="space-y-10">
            {byDay(entries).map(({ day, entries: those }) => (
              <section key={day} aria-label={day}>
                <h2 className="mb-3">{day}</h2>
                <ul className="divide-border border-border divide-y border-t">
                  {those.map((e) => (
                    <Row key={e.id} entry={e} onOpen={() => setOpened(e)} />
                  ))}
                </ul>
              </section>
            ))}
          </div>
        )}
        <div ref={sentinel} />
        {hasNextPage && (
          <div className="mt-4 flex justify-center">
            <button
              type="button"
              className={buttonStyles.outline}
              onClick={() => void fetchNextPage()}
              disabled={isFetchingNextPage}
            >
              {isFetchingNextPage ? "Loading…" : "Load older entries"}
            </button>
          </div>
        )}
        {opened && (
          <EntryDialog
            entry={opened}
            onClose={() => setOpened(null)}
            onFollow={(follow) => {
              setOpened(null);
              setFilters({ ...NO_AUDIT_FILTERS, ...follow });
            }}
          />
        )}
        {!hasNextPage && entries.length > 0 && (
          <p className="text-muted-foreground mt-6 text-sm">End of the log</p>
        )}
      </div>
    </>
  );
}

function Filter({ label, id, children }: { label: string; id: string; children: React.ReactNode }) {
  return (
    <div>
      <label htmlFor={id} className={labelStyles}>
        {label}
      </label>
      <div className="mt-2">{children}</div>
    </div>
  );
}

const PERIODS = [
  { label: "Today", days: 1 },
  { label: "Last 7 days", days: 7 },
  { label: "Last 30 days", days: 30 },
];

/** The last so many days, today included, as the date fields have them. */
function period(days: number, now: number): [string, string] {
  const from = new Date(now);
  from.setDate(from.getDate() - (days - 1));
  return [toDateInput(from.toISOString()), toDateInput(new Date(now).toISOString())];
}

/** The entries under the reader's own days, in the order they came. */
function byDay(entries: AuditEntry[]): { day: string; entries: AuditEntry[] }[] {
  const days: { day: string; entries: AuditEntry[] }[] = [];
  for (const entry of entries) {
    const day = formatDay(entry.createdAt);
    const last = days.at(-1);
    if (last?.day === day) last.entries.push(entry);
    else days.push({ day, entries: [entry] });
  }
  return days;
}

function Row({ entry: e, onOpen }: { entry: AuditEntry; onOpen: () => void }) {
  const detail = [e.actorId && shownEmail(e.actorEmail), sentence(e).detail]
    .filter(Boolean)
    .join(" · ");
  return (
    <li className="hover:after:bg-foreground/4 relative flex items-start gap-4 py-3.5 text-base transition-colors after:pointer-events-none after:absolute after:-inset-x-3 after:inset-y-0 after:rounded-lg after:transition-colors">
      <time
        dateTime={e.createdAt}
        className="text-muted-foreground w-16 shrink-0 text-sm leading-[1.6] tabular-nums"
      >
        {formatTime(e.createdAt)}
      </time>
      <div className="min-w-0 flex-1 leading-relaxed break-words">
        <EntryText entry={e} />
        {detail && <p className="text-muted-foreground text-sm">{detail}</p>}
      </div>
      <button
        type="button"
        onClick={onOpen}
        className="text-muted-foreground hover:text-foreground shrink-0 text-sm leading-[1.7] font-medium after:absolute after:inset-0"
      >
        Details
      </button>
    </li>
  );
}
