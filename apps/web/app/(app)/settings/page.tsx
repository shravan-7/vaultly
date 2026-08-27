import type { Metadata } from "next";
import { PageStub } from "@/components/app";

/**
 * Settings Page
 *
 * Settings entry point.
 *
 * TODO: Implement settings pages:
 * - Profile (name, avatar, password change)
 * - 2FA (TOTP setup/disable, email OTP toggle, backup codes)
 * - Workspace (name, slug, logo, danger zone)
 * - Members (member list, invite, role change, remove)
 * - Billing (plan display, usage bars, upgrade CTA)
 */
export const metadata: Metadata = {
  title: "Settings",
  description: "Profile, two-factor authentication, workspace, members, and billing.",
};

export default function SettingsPage() {
  return (
    <PageStub
      title="Settings"
      description="Your account and your workspace: who you are, how you sign in, who belongs, and what the vault costs."
      planned={[
        "Profile — name, avatar, password change",
        "Two-factor — TOTP setup, email OTP, backup codes",
        "Workspace — name, slug, logo, danger zone",
        "Members — invite, role change, remove",
        "Billing — plan display, usage, upgrade",
      ]}
    />
  );
}
