import type { Metadata } from "next";
import { PageStub } from "@/components/app";

/**
 * Security Settings
 *
 * TODO: Implement with:
 * - 2FA (TOTP setup/disable)
 * - Email OTP toggle
 * - Backup codes
 */
export const metadata: Metadata = { title: "Security" };

export default function SecuritySettingsPage() {
  return (
    <PageStub
      title="Security"
      description="How you prove it's you: a second factor on sign-in, and codes that work when the authenticator doesn't."
      planned={["TOTP authenticator setup and disable", "Email OTP toggle", "Backup codes"]}
    />
  );
}
