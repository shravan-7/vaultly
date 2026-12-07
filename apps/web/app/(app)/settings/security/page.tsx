import type { Metadata } from "next";
import { TwoFactorSettings } from "@/components/account/two-factor-settings";

/**
 * Security Settings - how you prove it's you: an authenticator app as a
 * second sign-in step, with backup codes (Slice 4.2). Email codes (4.3)
 * join it.
 */
export const metadata: Metadata = { title: "Security" };

export default function SecuritySettingsPage() {
  return <TwoFactorSettings />;
}
