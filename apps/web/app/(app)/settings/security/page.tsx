import type { Metadata } from "next";
import { ActiveSessions } from "@/components/account/active-sessions";
import { ChangePassword } from "@/components/account/change-password";
import { PasskeySettings } from "@/components/account/passkey-settings";
import { SignInMethods } from "@/components/account/sign-in-methods";
import { TwoFactorSettings } from "@/components/account/two-factor-settings";

/**
 * Security Settings - how you prove it's you: your password (changed here,
 * Slice 7.2) and connected
 * accounts like Google (Slice 4.6), passkeys (Slice 12.2), and a second sign-in step, an
 * authenticator app or email codes, with backup codes (Slices 4.2, 4.3);
 * and where the account is signed in (Slice 7.3).
 */
export const metadata: Metadata = { title: "Security" };

export default function SecuritySettingsPage() {
  return (
    <div className="space-y-14">
      <ChangePassword />
      <SignInMethods />
      <PasskeySettings />
      <TwoFactorSettings />
      <ActiveSessions />
    </div>
  );
}
