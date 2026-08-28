import type { Metadata } from "next";
import { PageStub } from "@/components/app";

/**
 * Billing Settings
 *
 * TODO: Implement with:
 * - Plan display
 * - Usage bars
 * - Upgrade CTA (UI only in v1 — no charge processing)
 */
export const metadata: Metadata = { title: "Billing" };

export default function BillingSettingsPage() {
  return (
    <PageStub
      title="Billing"
      description="What the vault costs and what it holds — your plan, and usage against its limits."
      planned={[
        "Plan display",
        "Usage — vaults, secrets, members",
        "Upgrade to Pro — interface only in v1, no charge processing",
      ]}
    />
  );
}
