import type { Metadata } from "next";
import { DashboardView } from "@/components/dashboard/dashboard-view";

/**
 * Dashboard Page
 *
 * Where the day starts: what waits on this person, how the workspace's secrets
 * are kept, and their own shortcuts (ADR-093).
 */
export const metadata: Metadata = {
  title: "Dashboard",
  description: "Your Vaultly workspace at a glance.",
};

export default function DashboardPage() {
  return <DashboardView />;
}
