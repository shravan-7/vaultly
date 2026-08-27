import type { Metadata } from "next";
import { PageStub } from "@/components/app";

/**
 * Audit Log Page
 *
 * Shows paginated audit log entries with filtering.
 *
 * TODO: Implement audit log with:
 * - Cursor-paginated audit log entries
 * - Filter by action, actor, date range
 * - CSV export trigger
 */
export const metadata: Metadata = {
  title: "Audit log",
  description: "The append-only record of every interaction with a secret.",
};

export default function AuditLogPage() {
  return (
    <PageStub
      title="Audit log"
      description="The append-only ledger of every interaction with a secret — addressed, filterable, and exportable. Rows are never rewritten."
      planned={[
        "Cursor-paginated ledger entries",
        "Filter by action, actor, and date range",
        "CSV export",
      ]}
    />
  );
}
