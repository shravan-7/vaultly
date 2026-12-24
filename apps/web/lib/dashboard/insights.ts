import {
  NO_AUDIT_FILTERS,
  serializeAuditFilters,
  type AuditFilterState,
} from "@/lib/audit/filters";
import { formatShortDay, toDateInput } from "@/lib/format";
import type { DashboardInsights } from "@/types";

/** Something worth a look: what happened, why it's here, and where to see it. */
export interface Finding {
  id: string;
  title: string;
  why: string;
  href: string;
  /** "See what" for many entries, "See entry" for one. */
  link: string;
}

const auditHref = (day: string, filters: Partial<AuditFilterState>) =>
  `/audit-log?${serializeAuditFilters({ ...NO_AUDIT_FILTERS, ...filters, fromDate: day, toDate: day })}`;

/** The rules' findings in words, the likeliest to matter first. */
export function findings(insights: DashboardInsights): Finding[] {
  return [
    ...insights.busyDays.map((b) => ({
      id: `busy ${b.actorId} ${b.date}`,
      title: `${b.name} opened ${b.opened.toLocaleString()} secrets`,
      why: `${formatShortDay(`${b.date}T00:00:00`)}. ${
        b.usual > 0 ? `Usually about ${b.usual.toLocaleString()} a day.` : "They rarely open any."
      }`,
      href: auditHref(b.date, { actorId: b.actorId }),
      link: "See what",
    })),
    ...insights.exports.map((x) => ({
      id: `export ${x.vaultId}`,
      title: `${x.vaultName || "A vault"} was exported`,
      why: `${x.name ? `${x.name}, ` : ""}${formatShortDay(x.at)}.${
        x.first ? " The first export in 90 days." : ""
      }`,
      href: auditHref(toDateInput(x.at), { action: "vault.exported" }),
      link: "See entry",
    })),
    ...insights.firstOpens.map((f) => ({
      id: `first ${f.actorId}`,
      title:
        f.opened === 1
          ? `${f.name} opened ${f.label}`
          : `${f.name} opened ${f.opened.toLocaleString()} secrets new to it`,
      why:
        f.opened === 1
          ? `${formatShortDay(f.at)}. A first for this service account.`
          : `The latest was ${f.label}, ${formatShortDay(f.at)}.`,
      href: auditHref(toDateInput(f.at), { actorId: f.actorId, action: "secret.viewed" }),
      link: "See what",
    })),
  ];
}
