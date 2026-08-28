import type { Metadata } from "next";
import { PageStub } from "@/components/app";

/**
 * Workspace Settings
 *
 * TODO: Implement with:
 * - Name, slug, logo
 * - Danger zone (transfer, delete)
 */
export const metadata: Metadata = { title: "Workspace" };

export default function WorkspaceSettingsPage() {
  return (
    <PageStub
      title="Workspace"
      description="The tenancy your vaults live in — its name, its address, and the actions that cannot be taken back."
      planned={["Name, slug, and logo", "Danger zone — transfer, delete"]}
    />
  );
}
