import type { Metadata } from "next";
import { PageStub } from "@/components/app";

/**
 * Members Settings
 *
 * TODO: Implement with:
 * - Member list
 * - Invite
 * - Role change
 * - Remove member
 */
export const metadata: Metadata = { title: "Members" };

export default function MembersSettingsPage() {
  return (
    <PageStub
      title="Members"
      description="Who belongs to this workspace, and what each of them can do inside it."
      planned={["Member list", "Invites", "Role change", "Remove member"]}
    />
  );
}
