import type { Metadata } from "next";
import { PageStub } from "@/components/app";

/**
 * Profile Settings
 *
 * TODO: Implement with:
 * - Name and avatar
 * - Password change
 */
export const metadata: Metadata = { title: "Profile" };

export default function ProfileSettingsPage() {
  return (
    <PageStub
      title="Profile"
      description="The identity the vault addresses you by — what teammates see on grants and ledger rows."
      planned={["Name", "Avatar", "Password change"]}
    />
  );
}
