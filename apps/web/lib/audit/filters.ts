import { AUDIT_ACTIONS, AUDIT_RESOURCE_TYPES } from "@/types";

/** What the audit log is narrowed to. Dates are the reader's own days. */
export interface AuditFilterState {
  actorId: string;
  action: string;
  resourceType: string;
  fromDate: string;
  toDate: string;
}

export const NO_AUDIT_FILTERS: AuditFilterState = {
  actorId: "",
  action: "",
  resourceType: "",
  fromDate: "",
  toDate: "",
};

const ACTIONS = new Set<string>(AUDIT_ACTIONS.flatMap((g) => g.actions));
const RESOURCES = new Set<string>(AUDIT_RESOURCE_TYPES);
const UUID = /^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i;

const isDay = (v: string) =>
  /^\d{4}-\d{2}-\d{2}$/.test(v) && !Number.isNaN(new Date(`${v}T00:00:00`).getTime());

/** Reads the filters from a URL; anything unknown is dropped. */
export function parseAuditFilters(params: URLSearchParams): AuditFilterState {
  const read = (name: string, ok: (v: string) => boolean) => {
    const v = params.get(name) ?? "";
    return ok(v) ? v : "";
  };
  return {
    actorId: read("actor", (v) => UUID.test(v)),
    action: read("action", (v) => ACTIONS.has(v)),
    resourceType: read("resource", (v) => RESOURCES.has(v)),
    fromDate: read("from", isDay),
    toDate: read("to", isDay),
  };
}

/** The query string for the filters; empty ones leave no trace. */
export function serializeAuditFilters(f: AuditFilterState): URLSearchParams {
  const params = new URLSearchParams();
  if (f.actorId) params.set("actor", f.actorId);
  if (f.action) params.set("action", f.action);
  if (f.resourceType) params.set("resource", f.resourceType);
  if (f.fromDate) params.set("from", f.fromDate);
  if (f.toDate) params.set("to", f.toDate);
  return params;
}
