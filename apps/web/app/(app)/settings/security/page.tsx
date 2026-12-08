import type { Metadata } from "next";
import { SignInMethods } from "@/components/account/sign-in-methods";
import { TwoFactorSettings } from "@/components/account/two-factor-settings";

/**
 * Security Settings - how you prove it's you: your password and connected
 * accounts like Google (Slice 4.6), and a second sign-in step, an
 * authenticator app or email codes, with backup codes (Slices 4.2, 4.3).
 */
export const metadata: Metadata = { title: "Security" };

export default function SecuritySettingsPage() {
  return (
    <div className="space-y-6">
      <SignInMethods />
      <TwoFactorSettings />
    </div>
  );
}
