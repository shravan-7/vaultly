import type { Metadata } from "next";
import { PageStub } from "@/components/app";
import { ExpiringSoonCard } from "@/components/dashboard/expiring-soon-card";

/**
 * Dashboard Page
 *
 * Shows recent activity feed, quick stats, and workspace overview.
 *
 * TODO: Implement dashboard with:
 * - Recent activity feed (audit log entries)
 * - Quick stats (vault count, secret count, active share links)
 * - Workspace selector
 */
export const metadata: Metadata = {
  title: "Dashboard",
  description: "Your Vaultly workspace at a glance.",
};

export default function DashboardPage() {
  return (
    <div className="mx-auto max-w-3xl space-y-8">
      <ExpiringSoonCard />
      <DashboardStub />
    </div>
  );
}

function DashboardStub() {
  return (
    <PageStub
      title="Dashboard"
      description="Your workspace at a glance — recent ledger entries, quick counts, and anything waiting on a decision."
      planned={[
        "Recent activity feed drawn from the audit ledger",
        "Quick counts — vaults, secrets, active share links",
        "Workspace selector",
      ]}
    />
  );
}
