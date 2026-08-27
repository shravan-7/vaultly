import { redirect } from "next/navigation";

/**
 * Settings entry - the first section.
 * The sections are real routes; /settings itself resolves to Profile.
 */
export default function SettingsPage() {
  redirect("/settings/profile");
}
