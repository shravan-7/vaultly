"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import { Download, ScrollText, X } from "lucide-react";
import {
  EmptyState,
  LoadError,
  PageHeader,
  buttonStyles,
  fieldStyles,
  labelStyles,
  toast,
} from "@/components/app";
import { NoPermission } from "@/components/app/no-permission";
import { WorkspaceGate } from "@/components/app/workspace-gate";
import { getErrorMessage } from "@/lib/api-errors";
import { useAuditActors, useAuditLog } from "@/lib/audit/hooks";
import { useSourceUrl } from "@/components/site-context";
import { formatDateTime } from "@/lib/format";
import { cn } from "@/lib/utils";
import { can } from "@/lib/workspace/permissions";
import { auditService, type AuditFilters } from "@/services/audit";
import { AUDIT_ACTIONS, AUDIT_RESOURCE_TYPES, type AuditEntry } from "@/types";
import { actionTone, describeEntry, resourceHref } from "./describe";

/**
 * AuditLogView - the workspace's append-only ledger
 *
 * Every recorded event, newest first: when, who, what, on which resource,
 * from where. Filters by actor, action, resource type and date range; scrolls
 * in cursor pages; exports the filtered ledger as CSV. Rows are never edited
 * (the database refuses), so nothing here offers to.
 */
export function AuditLogView() {
  return (
    <div className="mx-auto max-w-6xl">
      <WorkspaceGate>
        {(workspace) =>
          can(workspace.role, "view_audit") ? (
            <Ledger />
          ) : (
            <NoPermission what="The audit log" who="admins and the owner" />
          )
        }
      </WorkspaceGate>
    </div>
  );
}

interface FilterState {
  actorId: string;
  action: string;
  resourceType: string;
  fromDate: string;
  toDate: string;
}

const EMPTY: FilterState = { actorId: "", action: "", resourceType: "", fromDate: "", toDate: "" };

/** "secret.viewed" -> "Secret viewed": the filter speaks people, rows speak API. */
function actionLabel(action: string): string {
  const [noun = "", verb = ""] = action.split(".");
  return `${noun.charAt(0).toUpperCase()}${noun.slice(1)} ${verb}`;
}

/** Local calendar days → the API's [from, to) instants. */
function toApiFilters(f: FilterState): AuditFilters {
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
    from: f.fromDate ? startOf(f.fromDate).toISOString() : undefined,
    to: f.toDate ? next(f.toDate).toISOString() : undefined,
  };
}

function Ledger() {
  const sourceUrl = useSourceUrl();
  const [filters, setFilters] = useState<FilterState>(EMPTY);
  const apiFilters = useMemo(() => toApiFilters(filters), [filters]);
  const log = useAuditLog(apiFilters);
  const { data: actors } = useAuditActors();
  const [exporting, setExporting] = useState(false);
  const sentinel = useRef<HTMLDivElement>(null);

  const entries = log.data?.pages.flatMap((p) => p.entries) ?? [];
  const filtered = Object.values(filters).some(Boolean);
  const { hasNextPage, isFetchingNextPage, fetchNextPage } = log;

  // Infinite scroll: fetch the next page as the end of the ledger nears.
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

  const set = (key: keyof FilterState) => (value: string) =>
    setFilters((f) => ({ ...f, [key]: value }));

  const exportCsv = async () => {
    setExporting(true);
    try {
      const blob = await auditService.exportCsv(apiFilters);
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `audit-log-${new Date().toISOString().slice(0, 10)}.csv`;
      a.click();
      URL.revokeObjectURL(url);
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
        description="Every opening and every change in this workspace, newest first. Entries are append-only: nothing here can be edited or removed."
        actions={
          <>
            <a
              href={`${sourceUrl}/blob/main/docs/API_SPEC.md`}
              className={buttonStyles.ghost}
              aria-label="The audit log's API, in the source"
            >
              API: /audit-logs
            </a>
            <button
              type="button"
              className={buttonStyles.outline}
              onClick={() => void exportCsv()}
              disabled={exporting}
            >
              <Download size={14} strokeWidth={1.75} aria-hidden="true" />
              {exporting ? "Exporting…" : "Export CSV"}
            </button>
          </>
        }
      />

      <fieldset className="mt-8 grid gap-3 sm:grid-cols-2 lg:grid-cols-[1fr_1fr_160px_150px_150px_auto] lg:items-end">
        <legend className="sr-only">Filters</legend>
        <Filter label="Actor" id="f-actor">
          <select
            id="f-actor"
            value={filters.actorId}
            onChange={(e) => set("actorId")(e.target.value)}
            className={fieldStyles}
          >
            <option value="">Anyone</option>
            {(actors ?? []).map((a) => (
              <option key={a.id} value={a.id}>
                {a.email}
              </option>
            ))}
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
        <Filter label="Resource" id="f-resource">
          <select
            id="f-resource"
            value={filters.resourceType}
            onChange={(e) => set("resourceType")(e.target.value)}
            className={fieldStyles}
          >
            <option value="">Any</option>
            {AUDIT_RESOURCE_TYPES.map((t) => (
              <option key={t} value={t}>
                {t}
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
            className={cn(fieldStyles, "[color-scheme:dark]")}
          />
        </Filter>
        <Filter label="To" id="f-to">
          <input
            id="f-to"
            type="date"
            value={filters.toDate}
            min={filters.fromDate || undefined}
            onChange={(e) => set("toDate")(e.target.value)}
            className={cn(fieldStyles, "[color-scheme:dark]")}
          />
        </Filter>
        <button
          type="button"
          className={buttonStyles.ghost}
          onClick={() => setFilters(EMPTY)}
          disabled={!filtered}
        >
          <X size={14} strokeWidth={1.75} aria-hidden="true" />
          Clear
        </button>
      </fieldset>

      <div className="mt-6">
        {log.isPending ? (
          <div className="border-border h-64 animate-pulse rounded-lg border" aria-busy="true" />
        ) : log.isError ? (
          <LoadError what="the audit log" onRetry={() => void log.refetch()} />
        ) : entries.length === 0 ? (
          <EmptyState
            icon={ScrollText}
            title={filtered ? "No entries match" : "Nothing recorded yet"}
            description={
              filtered
                ? "Widen the filters or clear them to see the whole ledger."
                : "Entries appear here as soon as anyone stores, opens or changes something."
            }
          />
        ) : (
          <div className="border-border overflow-x-auto rounded-sm border">
            <table className="w-full min-w-[860px] text-left" aria-label="Audit log entries">
              <thead>
                <tr className="border-border bg-panel border-b">
                  {["When", "Actor", "Action", "Resource", "Details", "From"].map((h) => (
                    <th key={h} scope="col" className="microcap px-4 py-3 font-normal">
                      {h}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {entries.map((e) => (
                  <Row key={e.id} entry={e} />
                ))}
              </tbody>
            </table>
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
        {!hasNextPage && entries.length > 0 && (
          <p className="microcap mt-5 text-center text-[11px]">End of the ledger</p>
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

const TONE = {
  error: "border-error/40 text-error",
  sage: "border-sage-line text-sage",
  lav: "border-lav/40 text-lav",
  neutral: "border-border text-muted-foreground",
} as const;

function Row({ entry: e }: { entry: AuditEntry }) {
  const href = resourceHref(e);
  const label = e.resourceLabel || e.resourceType;
  return (
    <tr className="border-border-subtle border-b align-top last:border-b-0">
      <td className="text-muted-foreground px-4 py-3 font-mono text-[12px] whitespace-nowrap tabular-nums">
        <time dateTime={e.createdAt}>{formatDateTime(e.createdAt)}</time>
      </td>
      <td className="text-foreground px-4 py-3 font-mono text-[12.5px] tabular-nums">
        {e.actorEmail || (e.actorId ? "" : "System")}
      </td>
      <td className="px-4 py-3">
        <span
          className={`inline-flex h-6 items-center rounded-md border px-1.5 font-mono text-[12px] whitespace-nowrap tabular-nums ${TONE[actionTone(e.action)]}`}
        >
          {e.action}
        </span>
      </td>
      <td className="px-4 py-3">
        {href ? (
          <Link href={href} className="text-foreground text-[13px] font-medium underline">
            {label}
          </Link>
        ) : (
          <span className="text-foreground text-[13px] font-medium">{label}</span>
        )}
        <span className="text-faint block font-mono text-[11px] tabular-nums">
          {e.resourceType}
        </span>
      </td>
      <td className="text-muted-foreground px-4 py-3 font-mono text-[12px] tabular-nums">
        {describeEntry(e)}
      </td>
      <td
        className="text-faint px-4 py-3 font-mono text-[12px] tabular-nums"
        title={e.userAgent || undefined}
      >
        {e.ipAddress || "—"}
      </td>
    </tr>
  );
}
