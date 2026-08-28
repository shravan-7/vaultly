import type { Metadata } from "next";
import { PageStub } from "@/components/app";

/**
 * Vaults List Page
 *
 * Shows all vaults the user has access to, with search and filtering.
 *
 * TODO: Implement vaults list with:
 * - Vault cards with name, description, secret count
 * - Search by vault name
 * - Filter by environment tag (prod, staging, dev)
 * - Create new vault button
 */
export const metadata: Metadata = {
  title: "Vaults",
  description: "Every vault you can open, with search and filtering.",
};

export default function VaultsPage() {
  return (
    <PageStub
      title="Vaults"
      description="Every vault you have a grant to open — searchable, filterable, and extendable."
      planned={[
        "Vault list with name, description, and secret count",
        "Search by vault name",
        "Filter by environment tag (prod, staging, dev)",
        "Create a new vault",
      ]}
    />
  );
}
