import type { Metadata } from "next";
import { ServiceAccountsView } from "@/components/service-accounts/service-accounts-view";

/**
 * Service Accounts Settings - the workspace's non-person members for
 * scripts and CI (Slice 8.1). Owners and admins.
 */
export const metadata: Metadata = { title: "Service accounts" };

export default function ServiceAccountsSettingsPage() {
  return <ServiceAccountsView />;
}
