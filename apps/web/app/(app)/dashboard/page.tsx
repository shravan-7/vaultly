import type { Metadata } from "next";
import { DashboardView } from "@/components/dashboard/dashboard-view";

/**
 * Dashboard Page
 *
 * The workspace at a glance: counts, the two things that need a decision,
 * and the newest ledger entries (for roles allowed to read them).
 */
export const metadata: Metadata = {
  title: "Dashboard",
  description: "Your Vaultly workspace at a glance.",
};

export default function DashboardPage() {
  return <DashboardView />;
}
