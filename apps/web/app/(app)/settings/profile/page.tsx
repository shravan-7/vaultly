import type { Metadata } from "next";
import { ProfileSettings } from "@/components/account/profile-settings";

/**
 * Profile Settings - your name and email, and deleting the account
 * (Slices 2.1, 7.2). The password lives on the Security page.
 */
export const metadata: Metadata = { title: "Profile" };

export default function ProfileSettingsPage() {
  return <ProfileSettings />;
}
