import type { Metadata } from "next";
import { ProfileSettings } from "@/components/account/profile-settings";

/**
 * Profile Settings - name, email and whether the email is verified
 * (Slice 2.1). Name editing, avatar and password change come later.
 */
export const metadata: Metadata = { title: "Profile" };

export default function ProfileSettingsPage() {
  return <ProfileSettings />;
}
